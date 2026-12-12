package graphiql_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

var (
	fetcherURLPattern    = regexp.MustCompile(`url:\s*(".*"),`)
	fetcherSubURLPattern = regexp.MustCompile(`subscriptionUrl:\s*(".*"),`)
)

func FuzzParseURLsAndSRI(f *testing.F) {
	seeds := []string{
		"/graphql",
		"/graphql?a='&b=</script>\\",
		"https://api.example.com/graphql",
		"http://localhost:8000/graphql",
		"wss://api.example.com/graphql",
		"ws://localhost:8000/graphql",
		"//evil.example/graphql",
		`/\evil.example/graphql`,
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"vbscript:msgbox(1)",
		graphiql.ReactJSCDNSRI,
		"sha256-47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=",
		"sha384-invalid",
		"abc123XYZ+/=_-",
		"vendor/graphiql/graphiql.js",
		"../etc/passwd",
		"vendor\\graphiql.js",
		"en-US",
		"X-CSRF-TOKEN",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		if u, err := graphiql.ParseEndpointURL(input); err == nil {
			s := u.String()
			if s == "" || strings.HasPrefix(s, "//") || strings.HasPrefix(s, `/\`) {
				t.Fatalf("ParseEndpointURL accepted unsafe relative URL: %q", s)
			}
			lower := strings.ToLower(s)
			if !strings.HasPrefix(s, "/") && !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
				t.Fatalf("ParseEndpointURL accepted disallowed scheme: %q", s)
			}
		}

		if u, err := graphiql.ParseSubscriptionURL(input); err == nil {
			s := u.String()
			if s == "" || strings.HasPrefix(s, "//") || strings.HasPrefix(s, `/\`) {
				t.Fatalf("ParseSubscriptionURL accepted unsafe relative URL: %q", s)
			}
			lower := strings.ToLower(s)
			if !strings.HasPrefix(s, "/") &&
				!strings.HasPrefix(lower, "ws://") &&
				!strings.HasPrefix(lower, "wss://") &&
				!strings.HasPrefix(lower, "http://") &&
				!strings.HasPrefix(lower, "https://") {
				t.Fatalf("ParseSubscriptionURL accepted disallowed scheme: %q", s)
			}
		}

		if u, err := graphiql.ParseAssetURL(input); err == nil {
			_ = u.IsHTTPS()
			_ = u.IsAbsolute()
		}

		if h, err := graphiql.ParseSRIHash(input); err == nil {
			if h.String() != input {
				t.Fatalf("ParseSRIHash accepted non-canonical hash: %q -> %q", input, h.String())
			}
		}

		if n, err := graphiql.ParseCSPNonce(input); err == nil {
			if len(n.Value()) == 0 || len(n.Value()) > 512 {
				t.Fatalf("ParseCSPNonce accepted out-of-range length: %d", len(n.Value()))
			}
			if strings.ContainsAny(n.Value(), `"'<> `) {
				t.Fatalf("ParseCSPNonce accepted unsafe delimiter: %q", n.Value())
			}
		}

		if p, err := graphiql.ValidateLocalAssetPath(input); err == nil {
			segs := strings.Split(p, "/")
			if strings.HasPrefix(p, "/") || strings.Contains(p, `\`) || strings.Contains(p, ":") ||
				slices.Contains(segs, "") || slices.Contains(segs, ".") || slices.Contains(segs, "..") {
				t.Fatalf("ValidateLocalAssetPath accepted unsafe path: %q", p)
			}
		}

		_ = graphiql.ValidateLang(input)
		_ = graphiql.ValidateHeaderName(input)
		_ = graphiql.ValidateHeaderValue("X-Test", input)
		_ = graphiql.ValidateCSRFToken(input)
	})
}

func FuzzRenderHTML(f *testing.F) {
	f.Add("/graphql", "", "GraphiQL", "en", "", "X-Custom", "value", "")
	f.Add("/graphql?a='&b=</script>\\", "wss://example.com/ws", "</title><script>alert(1)</script>", "en-US", "nonce123+/=", "Authorization", "Bearer </script>\\", "csrf\"'><script>")
	f.Add("https://api.example.com/graphql", "https://sub.example.com/ws", "Title \u2028\u2029", "fr", "abc_def-012", "X-CSRF-TOKEN", "v", "tok-123")

	f.Fuzz(func(t *testing.T, endpoint, sub, title, lang, nonce, headerName, headerValue, csrf string) {
		var opts []graphiql.PageOption
		if _, err := graphiql.ParseEndpointURL(endpoint); err == nil {
			opts = append(opts, graphiql.WithEndpoint(endpoint))
		} else {
			endpoint = graphiql.DefaultEndpointURL
		}
		wantSub := ""
		if sub != "" {
			if _, err := graphiql.ParseSubscriptionURL(sub); err == nil {
				opts = append(opts, graphiql.WithSubscriptionEndpoint(sub))
				wantSub = sub
			}
		}
		opts = append(opts, graphiql.WithTitle(title))
		if graphiql.ValidateLang(lang) == nil {
			opts = append(opts, graphiql.WithLang(lang))
		}
		if nonce != "" && func() bool { _, err := graphiql.ParseCSPNonce(nonce); return err == nil }() {
			opts = append(opts, graphiql.WithCSPNonce(nonce))
		}
		if graphiql.ValidateHeaderName(headerName) == nil && graphiql.ValidateHeaderValue(headerName, headerValue) == nil {
			opts = append(opts, graphiql.WithHeader(headerName, headerValue))
		}
		if csrf != "" && graphiql.ValidateCSRFToken(csrf) == nil {
			opts = append(opts, graphiql.WithCSRFToken(csrf))
		}

		html, err := graphiql.RenderHTML(opts...)
		if err != nil {
			t.Fatalf("RenderHTML failed on validated options: %v", err)
		}

		lower := strings.ToLower(html)
		if open := strings.Count(lower, "<script"); open != 5 {
			t.Fatalf("expected 5 <script tags, got %d", open)
		}
		if close := strings.Count(lower, "</script>"); close != 5 {
			t.Fatalf("expected 5 </script> tags, got %d", close)
		}

		// Verify the rendered JS fetcher URL decodes back to the exact endpoint.
		match := fetcherURLPattern.FindStringSubmatch(html)
		if len(match) != 2 {
			t.Fatalf("missing url literal in rendered HTML")
		}
		var decoded string
		if err := json.Unmarshal([]byte(match[1]), &decoded); err != nil {
			t.Fatalf("rendered JS url literal %s failed JSON decode: %v", match[1], err)
		}
		if decoded != endpoint {
			t.Fatalf("decoded url %q != input %q", decoded, endpoint)
		}

		subMatch := fetcherSubURLPattern.FindStringSubmatch(html)
		if len(subMatch) != 2 {
			t.Fatalf("missing subscriptionUrl literal in rendered HTML")
		}
		var decodedSub string
		if err := json.Unmarshal([]byte(subMatch[1]), &decodedSub); err != nil {
			t.Fatalf("rendered JS subscriptionUrl literal %s failed JSON decode: %v", subMatch[1], err)
		}
		if decodedSub != wantSub {
			t.Fatalf("decoded subscriptionUrl %q != input %q", decodedSub, wantSub)
		}
	})
}
