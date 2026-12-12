package graphiql_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

func TestEndpointURLValidation(t *testing.T) {
	t.Parallel()

	valid := []string{
		"/graphql",
		"/api/v1/graphql?foo=bar",
		"http://localhost:8000/graphql",
		"https://api.example.com/graphql",
		"HTTPS://api.example.com:8443/graphql",
		"/graphql?a='&b=</script>\\",
	}
	for _, raw := range valid {
		u, err := graphiql.ParseEndpointURL(raw)
		if err != nil {
			t.Errorf("ParseEndpointURL(%q) unexpected error: %v", raw, err)
			continue
		}
		if u.String() != raw {
			t.Errorf("ParseEndpointURL(%q).String() = %q", raw, u.String())
		}
	}

	invalid := []string{
		"",
		"graphql",
		"//evil.example/graphql",
		`/\evil.example/graphql`,
		"javascript:alert(1)",
		"JAVASCRIPT:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"vbscript:msgbox(1)",
		"ws://example.com/graphql",
		"wss://example.com/graphql",
		"file:///etc/passwd",
		"/graphql\nX-Injected: 1",
		"/graphql\x00",
		" /graphql",
		"/graphql ",
		"https:///no-host",
		"https://example.com\\@evil.com/graphql",
		"https://example.com:99999/graphql",
		"https://exam ple.com/graphql",
	}
	for _, raw := range invalid {
		if _, err := graphiql.ParseEndpointURL(raw); !errors.Is(err, graphiql.ErrInvalidEndpointURL) {
			t.Errorf("ParseEndpointURL(%q) error = %v, want ErrInvalidEndpointURL", raw, err)
		}
	}
}

func TestSubscriptionURLValidation(t *testing.T) {
	t.Parallel()

	valid := []string{
		"/graphql/ws",
		"ws://localhost:8000/graphql",
		"wss://api.example.com/graphql",
		"http://localhost:8000/graphql",
		"https://api.example.com/graphql",
	}
	for _, raw := range valid {
		u, err := graphiql.ParseSubscriptionURL(raw)
		if err != nil {
			t.Errorf("ParseSubscriptionURL(%q) unexpected error: %v", raw, err)
			continue
		}
		if u.String() != raw {
			t.Errorf("ParseSubscriptionURL(%q).String() = %q", raw, u.String())
		}
	}

	invalid := []string{
		"",
		"//evil.example/ws",
		`/\evil.example/ws`,
		"javascript:alert(1)",
		"data:text/plain,hi",
		"wss:///missing-host",
		"ftp://example.com/ws",
	}
	for _, raw := range invalid {
		if _, err := graphiql.ParseSubscriptionURL(raw); !errors.Is(err, graphiql.ErrInvalidSubscriptionURL) {
			t.Errorf("ParseSubscriptionURL(%q) error = %v, want ErrInvalidSubscriptionURL", raw, err)
		}
	}
}

func TestAssetURLHelpers(t *testing.T) {
	t.Parallel()

	httpsURL := graphiql.MustParseAssetURL("Https://cdn.example.com/app.js")
	if !httpsURL.IsHTTPS() || !httpsURL.IsAbsolute() {
		t.Errorf("expected Https URL to be HTTPS and absolute")
	}

	httpURL := graphiql.MustParseAssetURL("http://cdn.example.com/app.js")
	if httpURL.IsHTTPS() || !httpURL.IsAbsolute() {
		t.Errorf("expected http URL to be non-HTTPS and absolute")
	}

	relURL := graphiql.MustParseAssetURL("/vendor/graphiql/app.js")
	if relURL.IsHTTPS() || relURL.IsAbsolute() {
		t.Errorf("expected relative URL to be non-HTTPS and non-absolute")
	}

	// Multibyte UTF-8 near index 8 must never panic.
	utf8Rel := graphiql.MustParseAssetURL("/a:????Ѓpath")
	if utf8Rel.IsHTTPS() {
		t.Errorf("expected relative UTF-8 path not to be HTTPS")
	}
}

func TestSRIHashParseComputeAndVerify(t *testing.T) {
	t.Parallel()

	payload := []byte("console.log('graphiql');")
	for _, alg := range []graphiql.SRIAlgorithm{graphiql.SHA256, graphiql.SHA384, graphiql.SHA512} {
		h, err := graphiql.ComputeSRIHash(alg, payload)
		if err != nil {
			t.Fatalf("ComputeSRIHash(%v): %v", alg, err)
		}
		if !strings.HasPrefix(h.String(), alg.Prefix()+"-") {
			t.Errorf("unexpected prefix for %v: %q", alg, h.String())
		}
		parsed, err := graphiql.ParseSRIHash(h.String())
		if err != nil {
			t.Fatalf("ParseSRIHash(%q): %v", h.String(), err)
		}
		if !parsed.Equal(h) {
			t.Errorf("parsed SRIHash does not equal computed hash")
		}
		if err := parsed.Verify("demo.js", payload); err != nil {
			t.Errorf("Verify valid payload failed: %v", err)
		}
		err = parsed.Verify("demo.js", []byte("tampered"))
		if !errors.Is(err, graphiql.ErrIntegrityMismatch) {
			t.Errorf("Verify tampered payload error = %v, want ErrIntegrityMismatch", err)
		}
	}

	invalid := []string{
		"",
		"md5-1234",
		"sha1-1234",
		"sha384",
		"sha384-",
		"sha384-not valid base64!",
		"sha256-AAAA",
		"SHA384-" + strings.TrimPrefix(graphiql.ReactJSCDNSRI, "sha384-"),
		graphiql.ReactJSCDNSRI + " ",
	}
	for _, raw := range invalid {
		if _, err := graphiql.ParseSRIHash(raw); !errors.Is(err, graphiql.ErrInvalidSRIHash) {
			t.Errorf("ParseSRIHash(%q) error = %v, want ErrInvalidSRIHash", raw, err)
		}
	}
}

func TestCSPNonceValidationAndRedaction(t *testing.T) {
	t.Parallel()

	secret := "nonceValueSecret123+/=_-"
	nonce, err := graphiql.ParseCSPNonce(secret)
	if err != nil {
		t.Fatalf("ParseCSPNonce: %v", err)
	}
	if nonce.Value() != secret {
		t.Fatalf("Value() = %q, want %q", nonce.Value(), secret)
	}

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, nil))
	logger.Info("nonce", "nonce", nonce)

	jsonBytes, err := json.Marshal(nonce)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	textBytes, err := nonce.MarshalText()
	if err != nil {
		t.Fatalf("MarshalText: %v", err)
	}

	for name, out := range map[string]string{
		"String":      nonce.String(),
		"GoString":    nonce.GoString(),
		"fmt %v":      fmt.Sprintf("%v", nonce),
		"fmt %#v":     fmt.Sprintf("%#v", nonce),
		"slog":        logBuf.String(),
		"MarshalJSON": string(jsonBytes),
		"MarshalText": string(textBytes),
	} {
		if strings.Contains(out, secret) {
			t.Errorf("%s leaked nonce: %q", name, out)
		}
	}

	for _, bad := range []string{"", `bad"nonce`, "bad nonce", "bad<script>", strings.Repeat("a", 513)} {
		if _, err := graphiql.ParseCSPNonce(bad); !errors.Is(err, graphiql.ErrInvalidCSPNonce) {
			t.Errorf("ParseCSPNonce(%q) error = %v, want ErrInvalidCSPNonce", bad, err)
		}
	}
}

func TestLocalAssetPathBlocksTraversal(t *testing.T) {
	t.Parallel()

	got, err := graphiql.ValidateLocalAssetPath("vendor/graphiql/graphiql.js")
	if err != nil || got != "vendor/graphiql/graphiql.js" {
		t.Fatalf("ValidateLocalAssetPath valid = (%q, %v)", got, err)
	}

	for _, bad := range []string{
		"",
		"/vendor/graphiql/graphiql.js",
		"../etc/passwd",
		"vendor/../../etc/passwd",
		"vendor/./graphiql.js",
		"vendor//graphiql.js",
		`vendor\graphiql.js`,
		"C:/vendor/graphiql.js",
		"vendor/graphiql\x00.js",
	} {
		if _, err := graphiql.ValidateLocalAssetPath(bad); !errors.Is(err, graphiql.ErrInvalidLocalAssetPath) {
			t.Errorf("ValidateLocalAssetPath(%q) error = %v, want ErrInvalidLocalAssetPath", bad, err)
		}
	}
}

func TestRenderHTMLEscapingCSPNonceAndHeaders(t *testing.T) {
	t.Parallel()

	secretHeader := "Bearer top-secret-header-token"
	secretCSRF := "csrf-secret-value-42"
	secretNonce := "rAnd0mN0nce+/=123"

	opts, err := graphiql.NewPageOptions(
		graphiql.WithEndpoint("/graphql?a='&b=</script>\\"),
		graphiql.WithSubscriptionEndpoint("wss://api.example.com/ws?x=</script>&y='\""),
		graphiql.WithTitle(`API </title><script>alert(1)</script> & "Explorer"`),
		graphiql.WithLang("en-US"),
		graphiql.WithCSPNonce(secretNonce),
		graphiql.WithHeader("Authorization", secretHeader),
		graphiql.WithHeader("X-CSRF-TOKEN", "should-be-superseded-by-csrf"),
		graphiql.WithCSRFToken(secretCSRF),
	)
	if err != nil {
		t.Fatalf("NewPageOptions: %v", err)
	}

	// Ensure PageOptions redacts all secrets across formatting/logging/JSON.
	for _, out := range []string{opts.String(), fmt.Sprintf("%#v", opts)} {
		for _, secret := range []string{secretHeader, secretCSRF, secretNonce} {
			if strings.Contains(out, secret) {
				t.Errorf("PageOptions leaked secret %q in %q", secret, out)
			}
		}
	}

	html, err := graphiql.RenderPage(opts)
	if err != nil {
		t.Fatalf("RenderPage: %v", err)
	}

	if !strings.Contains(html, `<html lang="en-US">`) {
		t.Errorf("missing lang attribute")
	}
	if !strings.Contains(html, `<meta name="csrf-token" content="csrf-secret-value-42" />`) {
		t.Errorf("missing csrf-token meta tag")
	}
	if strings.Contains(html, `<script>alert(1)</script>`) {
		t.Errorf("unescaped script tag appeared in rendered HTML")
	}
	if strings.Contains(strings.ToLower(html), "</script>\\") {
		t.Errorf("unescaped </script> breakout sequence appeared in rendered HTML")
	}
	if strings.Contains(html, "should-be-superseded-by-csrf") {
		t.Errorf("static X-CSRF-TOKEN header should be superseded when CSRFToken is configured")
	}
	if !strings.Contains(html, `"X-CSRF-TOKEN": document.querySelector('meta[name="csrf-token"]')?.content ?? ''`) {
		t.Errorf("missing runtime CSRF header reader in fetcher config")
	}
	if !strings.Contains(html, `"Authorization": "Bearer top-secret-header-token"`) {
		t.Errorf("missing static Authorization header in fetcher config")
	}

	// Verify an exact HTML nonce attribute (not data-nonce) is emitted on <style>, both stylesheets, all 4 external scripts, and the inline script (8 total).
	nonceTagRe := regexp.MustCompile(`<(?:style|link|script)\b[^>]*\snonce="` + regexp.QuoteMeta(secretNonce) + `"`)
	if matches := nonceTagRe.FindAllString(html, -1); len(matches) != 8 {
		t.Errorf("expected 8 tag nonce attributes, got %d", len(matches))
	}

	// Verify exact <script and </script tag balance: 4 external + 1 inline = 5.
	lower := strings.ToLower(html)
	if openCount := strings.Count(lower, "<script"); openCount != 5 {
		t.Errorf("expected 5 <script tags, got %d", openCount)
	}
	if closeCount := strings.Count(lower, "</script>"); closeCount != 5 {
		t.Errorf("expected 5 </script> tags, got %d", closeCount)
	}
}

func TestDiagnosticRedactionAcrossAllOutputMethodsAndMalformedErrors(t *testing.T) {
	t.Parallel()

	epSecret := "ep-secret-query-token"
	epPass := "ep-basic-pass"
	subSecret := "sub-secret-query-token"
	subPass := "sub-basic-pass"
	headerSecret := "Bearer header-secret-token"
	csrfSecret := "csrf-secret-token"
	nonceSecret := "nonceSecret+/=999"

	opts, err := graphiql.NewPageOptions(
		graphiql.WithEndpoint("https://user:"+epPass+"@api.example.com/graphql?token="+epSecret+"#epfrag"),
		graphiql.WithSubscriptionEndpoint("wss://subuser:"+subPass+"@api.example.com/ws?sig="+subSecret+"#subfrag"),
		graphiql.WithCSPNonce(nonceSecret),
		graphiql.WithHeader("Authorization", headerSecret),
		graphiql.WithCSRFToken(csrfSecret),
	)
	if err != nil {
		t.Fatalf("NewPageOptions: %v", err)
	}
	data, err := opts.BuildTemplateData()
	if err != nil {
		t.Fatalf("BuildTemplateData: %v", err)
	}

	secrets := []string{epSecret, epPass, "epfrag", subSecret, subPass, "subfrag", headerSecret, csrfSecret, nonceSecret}
	checkAllMethods := func(label string, v interface {
		String() string
		GoString() string
		MarshalText() ([]byte, error)
		MarshalJSON() ([]byte, error)
	}) {
		t.Helper()
		var logBuf bytes.Buffer
		slog.New(slog.NewTextHandler(&logBuf, nil)).Info("diag", "val", v)
		textBytes, err := v.MarshalText()
		if err != nil {
			t.Fatalf("%s MarshalText: %v", label, err)
		}
		jsonBytes, err := v.MarshalJSON()
		if err != nil {
			t.Fatalf("%s MarshalJSON: %v", label, err)
		}
		outputs := map[string]string{
			"String":      v.String(),
			"GoString":    v.GoString(),
			"Format":      fmt.Sprintf("%v %+v %#v", v, v, v),
			"LogValue":    logBuf.String(),
			"MarshalText": string(textBytes),
			"MarshalJSON": string(jsonBytes),
		}
		for method, out := range outputs {
			for _, secret := range secrets {
				if strings.Contains(out, secret) {
					t.Errorf("%s.%s leaked %q: %s", label, method, secret, out)
				}
			}
		}
	}

	checkAllMethods("PageOptions", opts)
	checkAllMethods("TemplateData", data)

	// Intentional rendering must preserve full validated endpoint URLs.
	rendered, err := graphiql.RenderPage(opts)
	if err != nil {
		t.Fatalf("RenderPage: %v", err)
	}
	if !strings.Contains(rendered, epSecret) || !strings.Contains(rendered, subSecret) {
		t.Errorf("RenderPage should retain full configured endpoint URLs for browser rendering")
	}

	// Malformed URL parse errors and SanitizeURLForDiagnostics must fail closed without echoing secrets.
	malformed := "https://user:malformedpass@bad host/graphql?sig=malformedsecret#frag"
	if _, err := graphiql.ParseEndpointURL(malformed); err == nil {
		t.Fatalf("expected malformed URL error")
	} else {
		for _, secret := range []string{"malformedpass", "malformedsecret", "frag"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("ParseEndpointURL error leaked %q: %v", secret, err)
			}
		}
	}
	for _, bad := range []string{
		malformed,
		" https://user:spacepass@example.com/graphql",
		"javascript:secretToken()",
		"//user:relpass@evil.example/x",
		"https:///user:triplepass@example.com/graphql?token=triplesecret",
		"wss:///user:subtriple@example.com/sub?token=subsecret",
		`http://\user:slashpass@example.com/graphql`,
	} {
		sanitized := graphiql.SanitizeURLForDiagnostics(bad)
		if sanitized != "[REDACTED URL]" {
			t.Errorf("SanitizeURLForDiagnostics(%q) = %q, want [REDACTED URL]", bad, sanitized)
		}
	}

	// Directly constructed TemplateData with malformed triple-slash URLs must redact across all 6 diagnostic methods.
	malformedData := graphiql.TemplateData{
		Title:           "GraphiQL",
		Lang:            "en",
		URL:             "https:///user:" + epPass + "@example.com/graphql?token=" + epSecret,
		SubscriptionURL: "wss:///user:" + subPass + "@example.com/sub?token=" + subSecret,
	}
	checkAllMethods("malformed TemplateData", malformedData)
	if !strings.Contains(malformedData.String(), "[REDACTED URL]") {
		t.Errorf("TemplateData.String() did not fail closed for malformed URL: %q", malformedData.String())
	}

	// Oversized SRI hash must be rejected before base64 decoding.
	oversized := "sha384-" + strings.Repeat("A", 1<<16)
	if _, err := graphiql.ParseSRIHash(oversized); !errors.Is(err, graphiql.ErrInvalidSRIHash) {
		t.Errorf("oversized SRI error = %v, want ErrInvalidSRIHash", err)
	}
}
