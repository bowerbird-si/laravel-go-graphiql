package graphiql_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

func loadFixtureCase(t *testing.T, fileName, caseID string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "conformance", fileName))
	if err != nil {
		t.Fatalf("read fixture %s: %v", fileName, err)
	}
	var envelope struct {
		Cases []json.RawMessage `json:"cases"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("unmarshal %s: %v", fileName, err)
	}
	for _, entry := range envelope.Cases {
		var meta struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(entry, &meta); err != nil {
			t.Fatalf("unmarshal case id in %s: %v", fileName, err)
		}
		if meta.ID == caseID {
			return entry
		}
	}
	t.Fatalf("fixture %s missing case %q", fileName, caseID)
	return nil
}

func TestConformanceAssetLocalPathsAndCDNDefaults(t *testing.T) {
	t.Parallel()

	var constantsCase struct {
		ID     string `json:"id"`
		Assets map[string]struct {
			LocalPath string `json:"local_path"`
			SourceURL string `json:"source_url"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "assets.json", "asset:constants"), &constantsCase); err != nil {
		t.Fatalf("decode asset:constants: %v", err)
	}

	byKey := map[string]graphiql.AssetKind{
		"react_js":            graphiql.AssetReactJS,
		"react_dom_js":        graphiql.AssetReactDOMJS,
		"graphiql_css":        graphiql.AssetGraphiQLCSS,
		"plugin_explorer_css": graphiql.AssetPluginExplorerCSS,
		"favicon":             graphiql.AssetFavicon,
		"graphiql_js":         graphiql.AssetGraphiQLJS,
		"plugin_explorer_js":  graphiql.AssetPluginExplorerJS,
	}

	defaults := graphiql.DefaultAssets()
	for key, kind := range byKey {
		entry, ok := constantsCase.Assets[key]
		if !ok {
			t.Fatalf("[%s] missing fixture asset key %q", constantsCase.ID, key)
		}
		if got := kind.LocalPath(); got != entry.LocalPath {
			t.Errorf("[%s] %s local path = %q, want %q", constantsCase.ID, key, got, entry.LocalPath)
		}
		asset, ok := defaults.Get(kind)
		if !ok {
			t.Fatalf("[%s] DefaultAssets missing kind %v", constantsCase.ID, kind)
		}
		if !asset.URL.IsHTTPS() {
			t.Errorf("[%s] %s default CDN URL %q must use HTTPS", constantsCase.ID, key, asset.URL.String())
		}
		wantSRI := map[graphiql.AssetKind]string{
			graphiql.AssetReactJS:           graphiql.ReactJSCDNSRI,
			graphiql.AssetReactDOMJS:        graphiql.ReactDOMJSCDNSRI,
			graphiql.AssetGraphiQLCSS:       graphiql.GraphiQLCSSCDNSRI,
			graphiql.AssetPluginExplorerCSS: graphiql.PluginExplorerCSSCDNSRI,
			graphiql.AssetFavicon:           graphiql.FaviconCDNSRI,
			graphiql.AssetGraphiQLJS:        graphiql.GraphiQLJSCDNSRI,
			graphiql.AssetPluginExplorerJS:  graphiql.PluginExplorerJSCDNSRI,
		}[kind]
		if asset.Integrity.IsZero() || asset.Integrity.String() != wantSRI {
			t.Errorf("[%s] %s default CDN asset SRI = %q, want %q", constantsCase.ID, key, asset.Integrity.String(), wantSRI)
		}
		if kind.SupportsHTMLSRI() && asset.CrossOrigin != graphiql.CrossOriginAnonymous {
			t.Errorf("[%s] %s default CDN asset crossorigin = %q, want anonymous", constantsCase.ID, key, asset.CrossOrigin)
		}
		// Pinned exact versions differ deliberately from floating major tags in the fixture.
		if asset.URL.String() == entry.SourceURL {
			t.Errorf("[%s] %s default CDN URL should be version/commit-pinned, not floating %q", constantsCase.ID, key, entry.SourceURL)
		}
	}

	var fallbackCase struct {
		ID       string            `json:"id"`
		Resolved map[string]string `json:"resolved"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "assets.json", "asset:available-cdn-fallback"), &fallbackCase); err != nil {
		t.Fatalf("decode asset:available-cdn-fallback: %v", err)
	}
	resolved, err := defaults.ResolveLocal(
		func(string) bool { return false },
		func(p string) (graphiql.AssetURL, error) { return graphiql.ParseAssetURL("http://localhost/" + p) },
	)
	if err != nil {
		t.Fatalf("[%s] ResolveLocal: %v", fallbackCase.ID, err)
	}
	for key, kind := range byKey {
		asset, _ := resolved.Get(kind)
		defAsset, _ := defaults.Get(kind)
		if asset != defAsset {
			t.Errorf("[%s] %s fell back to %+v, want pinned CDN default %+v", fallbackCase.ID, key, asset, defAsset)
		}
	}
}

func TestConformanceAssetLocalOverrides(t *testing.T) {
	t.Parallel()

	byKey := map[string]graphiql.AssetKind{
		"react_js":            graphiql.AssetReactJS,
		"react_dom_js":        graphiql.AssetReactDOMJS,
		"graphiql_css":        graphiql.AssetGraphiQLCSS,
		"plugin_explorer_css": graphiql.AssetPluginExplorerCSS,
		"favicon":             graphiql.AssetFavicon,
		"graphiql_js":         graphiql.AssetGraphiQLJS,
		"plugin_explorer_js":  graphiql.AssetPluginExplorerJS,
	}

	// Full local override case.
	var localAll struct {
		ID       string            `json:"id"`
		AppURL   string            `json:"app_url"`
		Resolved map[string]string `json:"resolved"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "assets.json", "asset:available-local-override"), &localAll); err != nil {
		t.Fatalf("decode asset:available-local-override: %v", err)
	}
	allLocal, err := graphiql.DefaultAssets().ResolveLocal(
		func(string) bool { return true },
		func(p string) (graphiql.AssetURL, error) { return graphiql.ParseAssetURL(localAll.AppURL + "/" + p) },
	)
	if err != nil {
		t.Fatalf("[%s] ResolveLocal: %v", localAll.ID, err)
	}
	for key, kind := range byKey {
		asset, _ := allLocal.Get(kind)
		if asset.URL.String() != localAll.Resolved[key] {
			t.Errorf("[%s] %s = %q, want %q", localAll.ID, key, asset.URL.String(), localAll.Resolved[key])
		}
		if !asset.Integrity.IsZero() || asset.CrossOrigin != graphiql.CrossOriginNone {
			t.Errorf("[%s] %s local override should omit cross-origin CDN SRI/crossorigin", localAll.ID, key)
		}
	}

	// Partial local override case.
	var partial struct {
		ID             string            `json:"id"`
		PresentLocally []string          `json:"present_locally"`
		Resolved       map[string]string `json:"resolved"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "assets.json", "asset:available-partial-local"), &partial); err != nil {
		t.Fatalf("decode asset:available-partial-local: %v", err)
	}
	presentPaths := make(map[string]bool)
	for _, key := range partial.PresentLocally {
		presentPaths[byKey[key].LocalPath()] = true
	}
	defaults := graphiql.DefaultAssets()
	partialResolved, err := defaults.ResolveLocal(
		func(p string) bool { return presentPaths[p] },
		func(p string) (graphiql.AssetURL, error) { return graphiql.ParseAssetURL("http://localhost/" + p) },
	)
	if err != nil {
		t.Fatalf("[%s] ResolveLocal: %v", partial.ID, err)
	}
	for key, kind := range byKey {
		asset, _ := partialResolved.Get(kind)
		if slices.Contains(partial.PresentLocally, key) {
			if asset.URL.String() != partial.Resolved[key] {
				t.Errorf("[%s] local %s = %q, want %q", partial.ID, key, asset.URL.String(), partial.Resolved[key])
			}
			if !asset.Integrity.IsZero() {
				t.Errorf("[%s] local %s should not retain CDN SRI", partial.ID, key)
			}
		} else {
			defAsset, _ := defaults.Get(kind)
			if asset != defAsset {
				t.Errorf("[%s] CDN fallback %s = %+v, want %+v", partial.ID, key, asset, defAsset)
			}
		}
	}
}

func TestConformanceDownloadOrder(t *testing.T) {
	t.Parallel()

	var cmdCase struct {
		ID            string   `json:"id"`
		DownloadOrder []string `json:"download_order"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "assets.json", "command:download-assets-metadata"), &cmdCase); err != nil {
		t.Fatalf("decode command:download-assets-metadata: %v", err)
	}

	var got []string
	for _, kind := range graphiql.DownloadOrder() {
		got = append(got, kind.LocalPath())
	}
	if !slices.Equal(got, cmdCase.DownloadOrder) {
		t.Errorf("[%s] DownloadOrder = %v, want %v", cmdCase.ID, got, cmdCase.DownloadOrder)
	}
}

func TestConformanceRenderedHTMLStructureAndCustomEndpoints(t *testing.T) {
	t.Parallel()

	type renderFacts struct {
		HasDoctype             bool            `json:"has_doctype"`
		HTMLLang               string          `json:"html_lang"`
		MetaCharset            string          `json:"meta_charset"`
		MetaViewport           string          `json:"meta_viewport"`
		Title                  string          `json:"title"`
		CSSTokens              map[string]bool `json:"css_tokens"`
		HasGraphiQLDiv         bool            `json:"has_graphiql_div"`
		LoadingText            string          `json:"loading_text"`
		FetcherURL             string          `json:"fetcher_url"`
		FetcherSubscriptionURL string          `json:"fetcher_subscription_url"`
		HasExplorerPlugin      bool            `json:"has_explorer_plugin"`
		HasReactDOMRender      bool            `json:"has_react_dom_render"`
	}

	assertFacts := func(t *testing.T, caseID, html string, facts renderFacts) {
		t.Helper()
		if facts.HasDoctype && !strings.HasPrefix(html, "<!DOCTYPE html>") {
			t.Errorf("[%s] missing <!DOCTYPE html>", caseID)
		}
		if !strings.Contains(html, `<html lang="`+facts.HTMLLang+`">`) {
			t.Errorf("[%s] missing <html lang=%q>", caseID, facts.HTMLLang)
		}
		if !strings.Contains(html, `<meta charset="`+facts.MetaCharset+`" />`) {
			t.Errorf("[%s] missing charset %q", caseID, facts.MetaCharset)
		}
		if !strings.Contains(html, `<meta name="viewport" content="`+facts.MetaViewport+`" />`) {
			t.Errorf("[%s] missing viewport %q", caseID, facts.MetaViewport)
		}
		if !strings.Contains(html, `<title>`+facts.Title+`</title>`) {
			t.Errorf("[%s] missing title %q", caseID, facts.Title)
		}
		for token, expected := range facts.CSSTokens {
			if expected && !strings.Contains(html, token) {
				t.Errorf("[%s] missing CSS token %q", caseID, token)
			}
		}
		if facts.HasGraphiQLDiv && !strings.Contains(html, `<div id="graphiql">`) {
			t.Errorf("[%s] missing #graphiql div", caseID)
		}
		if !strings.Contains(html, facts.LoadingText) {
			t.Errorf("[%s] missing loading text %q", caseID, facts.LoadingText)
		}
		wantURL, _ := json.Marshal(facts.FetcherURL)
		wantSub, _ := json.Marshal(facts.FetcherSubscriptionURL)
		if !strings.Contains(html, "url: "+string(wantURL)+",") {
			t.Errorf("[%s] missing fetcher url %s", caseID, string(wantURL))
		}
		if !strings.Contains(html, "subscriptionUrl: "+string(wantSub)+",") {
			t.Errorf("[%s] missing fetcher subscriptionUrl %s", caseID, string(wantSub))
		}
		if facts.HasExplorerPlugin && !strings.Contains(html, "GraphiQLPluginExplorer.explorerPlugin()") {
			t.Errorf("[%s] missing GraphiQLPluginExplorer.explorerPlugin()", caseID)
		}
		if facts.HasReactDOMRender && !strings.Contains(html, "ReactDOM.render(") {
			t.Errorf("[%s] missing ReactDOM.render(", caseID)
		}
	}

	// render:default
	var defaultCase struct {
		ID    string      `json:"id"`
		Facts renderFacts `json:"facts"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "render.json", "render:default"), &defaultCase); err != nil {
		t.Fatalf("decode render:default: %v", err)
	}
	html, err := graphiql.RenderHTML()
	if err != nil {
		t.Fatalf("[%s] RenderHTML: %v", defaultCase.ID, err)
	}
	assertFacts(t, defaultCase.ID, html, defaultCase.Facts)
	// Pinned CDN assets emit 6 SRI integrity attributes and 6 crossorigin="anonymous" attributes.
	if got := strings.Count(html, `integrity="sha384-`); got != 6 {
		t.Errorf("[%s] expected 6 sha384 integrity attributes, got %d", defaultCase.ID, got)
	}
	if got := strings.Count(html, `crossorigin="anonymous"`); got != 6 {
		t.Errorf("[%s] expected 6 crossorigin=\"anonymous\" attributes, got %d", defaultCase.ID, got)
	}

	// render:custom-endpoints
	var customCase struct {
		ID    string      `json:"id"`
		Facts renderFacts `json:"facts"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "render.json", "render:custom-endpoints"), &customCase); err != nil {
		t.Fatalf("decode render:custom-endpoints: %v", err)
	}
	customHTML, err := graphiql.RenderHTML(
		graphiql.WithEndpoint(customCase.Facts.FetcherURL),
		graphiql.WithSubscriptionEndpoint(customCase.Facts.FetcherSubscriptionURL),
	)
	if err != nil {
		t.Fatalf("[%s] RenderHTML: %v", customCase.ID, err)
	}
	assertFacts(t, customCase.ID, customHTML, customCase.Facts)

	// render:local-assets
	var localCase struct {
		ID    string `json:"id"`
		Facts struct {
			renderFacts
			HeadScripts     []string `json:"head_scripts"`
			HeadStylesheets []string `json:"head_stylesheets"`
			FaviconHref     string   `json:"favicon_href"`
			BodyScripts     []string `json:"body_scripts"`
		} `json:"facts"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "render.json", "render:local-assets"), &localCase); err != nil {
		t.Fatalf("decode render:local-assets: %v", err)
	}
	localAssets, err := graphiql.DefaultAssets().ResolveLocal(
		func(string) bool { return true },
		func(p string) (graphiql.AssetURL, error) { return graphiql.ParseAssetURL("http://localhost/" + p) },
	)
	if err != nil {
		t.Fatalf("[%s] ResolveLocal: %v", localCase.ID, err)
	}
	localHTML, err := graphiql.RenderHTML(graphiql.WithAssets(localAssets))
	if err != nil {
		t.Fatalf("[%s] RenderHTML: %v", localCase.ID, err)
	}
	assertFacts(t, localCase.ID, localHTML, localCase.Facts.renderFacts)
	for _, want := range slices.Concat(localCase.Facts.HeadScripts, localCase.Facts.HeadStylesheets, localCase.Facts.BodyScripts, []string{localCase.Facts.FaviconHref}) {
		if !strings.Contains(localHTML, want) {
			t.Errorf("[%s] local rendered HTML missing %q", localCase.ID, want)
		}
	}
	if strings.Contains(localHTML, "integrity=") {
		t.Errorf("[%s] local rendered HTML should not emit cross-origin CDN integrity attributes", localCase.ID)
	}

	// render:omitted-endpoint (diverged: core rejects empty endpoint URL and defaults to /graphql).
	var omittedCase struct {
		ID         string `json:"id"`
		FetcherURL string `json:"fetcher_url"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "render.json", "render:omitted-endpoint"), &omittedCase); err != nil {
		t.Fatalf("decode render:omitted-endpoint: %v", err)
	}
	if _, err := graphiql.ParseEndpointURL(omittedCase.FetcherURL); !errors.Is(err, graphiql.ErrInvalidEndpointURL) {
		t.Errorf("[%s] empty endpoint URL should be rejected with ErrInvalidEndpointURL, got %v", omittedCase.ID, err)
	}
}

func TestConformanceEscapingAndURLValidation(t *testing.T) {
	t.Parallel()

	// render:escaping-special-chars
	var escCase struct {
		ID            string `json:"id"`
		EndpointInput string `json:"endpoint_input"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "render.json", "render:escaping-special-chars"), &escCase); err != nil {
		t.Fatalf("decode render:escaping-special-chars: %v", err)
	}
	html, err := graphiql.RenderHTML(graphiql.WithEndpoint(escCase.EndpointInput))
	if err != nil {
		t.Fatalf("[%s] RenderHTML(%q): %v", escCase.ID, escCase.EndpointInput, err)
	}
	if strings.Contains(strings.ToLower(html), "</script>\\") {
		t.Errorf("[%s] rendered HTML contains unescaped </script> breakout", escCase.ID)
	}
	urlLineRe := regexp.MustCompile(`url:\s*(".*"),`)
	match := urlLineRe.FindStringSubmatch(html)
	if len(match) != 2 {
		t.Fatalf("[%s] could not extract JS url literal from rendered HTML", escCase.ID)
	}
	var decoded string
	if err := json.Unmarshal([]byte(match[1]), &decoded); err != nil {
		t.Fatalf("[%s] JS url literal %s is not valid JSON string: %v", escCase.ID, match[1], err)
	}
	if decoded != escCase.EndpointInput {
		t.Errorf("[%s] decoded JS url = %q, want exact roundtrip %q", escCase.ID, decoded, escCase.EndpointInput)
	}

	// controller:maybe-url
	var maybeURLCase struct {
		ID     string             `json:"id"`
		Inputs map[string]*string `json:"inputs"`
	}
	if err := json.Unmarshal(loadFixtureCase(t, "routes.json", "controller:maybe-url"), &maybeURLCase); err != nil {
		t.Fatalf("decode controller:maybe-url: %v", err)
	}
	if rel := maybeURLCase.Inputs["relative"]; rel == nil {
		t.Fatalf("[%s] missing relative input", maybeURLCase.ID)
	} else if u, err := graphiql.ParseEndpointURL(*rel); err != nil || u.String() != *rel {
		t.Errorf("[%s] relative endpoint %q failed: (%q, %v)", maybeURLCase.ID, *rel, u.String(), err)
	}
	if https := maybeURLCase.Inputs["https"]; https == nil {
		t.Fatalf("[%s] missing https input", maybeURLCase.ID)
	} else if u, err := graphiql.ParseEndpointURL(*https); err != nil || u.String() != *https {
		t.Errorf("[%s] https endpoint %q failed: (%q, %v)", maybeURLCase.ID, *https, u.String(), err)
	}
	if wss := maybeURLCase.Inputs["wss"]; wss == nil {
		t.Fatalf("[%s] missing wss input", maybeURLCase.ID)
	} else if u, err := graphiql.ParseSubscriptionURL(*wss); err != nil || u.String() != *wss {
		t.Errorf("[%s] wss subscription %q failed: (%q, %v)", maybeURLCase.ID, *wss, u.String(), err)
	}
	if js := maybeURLCase.Inputs["javascript"]; js == nil {
		t.Fatalf("[%s] missing javascript input", maybeURLCase.ID)
	} else {
		if _, err := graphiql.ParseEndpointURL(*js); !errors.Is(err, graphiql.ErrInvalidEndpointURL) {
			t.Errorf("[%s] unsafe scheme %q must fail ParseEndpointURL, got %v", maybeURLCase.ID, *js, err)
		}
		if _, err := graphiql.ParseSubscriptionURL(*js); !errors.Is(err, graphiql.ErrInvalidSubscriptionURL) {
			t.Errorf("[%s] unsafe scheme %q must fail ParseSubscriptionURL, got %v", maybeURLCase.ID, *js, err)
		}
		if _, err := graphiql.ParseAssetURL(*js); !errors.Is(err, graphiql.ErrInvalidAssetURL) {
			t.Errorf("[%s] unsafe scheme %q must fail ParseAssetURL, got %v", maybeURLCase.ID, *js, err)
		}
	}
}
