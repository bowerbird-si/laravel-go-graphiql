// Provenance: ported from views/index.blade.php in mll-lab/laravel-graphiql
// v4.2.0 (MIT), rendered with Go's context-aware html/template escaping,
// Subresource Integrity attributes, Content Security Policy nonces, and
// optional CSRF/custom fetcher headers.

package graphiql

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
)

// DefaultTitle is the default HTML <title> text ("GraphiQL").
const DefaultTitle = "GraphiQL"

// DefaultLang is the default HTML <html lang="..."> tag ("en").
const DefaultLang = "en"

// DefaultCSRFHeaderName is the default HTTP header sent when a CSRF token is
// configured ("X-CSRF-TOKEN").
const DefaultCSRFHeaderName = "X-CSRF-TOKEN"

// DefaultTemplate is the html/template source used by [RenderPage],
// [WritePage], and the Laravel for Go adapter's default graphiql::index view.
//
// All HTML text, HTML attributes, and JavaScript values inside <script> are
// escaped context-aware by Go's html/template.
const DefaultTemplate = `<!DOCTYPE html>
<html lang="{{.Lang}}">
<head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0" />
{{- if .CSRFToken}}
    <meta name="csrf-token" content="{{.CSRFToken}}" />
{{- end}}
    <title>{{.Title}}</title>
    <style{{with .NonceAttr}} {{.}}{{end}}>
        body {
            margin: 0;
            overflow: hidden; /* in Firefox */
        }

        #graphiql {
            height: 100dvh;
        }

        #graphiql-loading {
            height: 100%;
            display: flex;
            align-items: center;
            justify-content: center;
            font-size: 4rem;
        }

        .docExplorerWrap {
            /* Allow scrolling, see https://github.com/graphql/graphiql/issues/3098. */
            overflow: auto !important;
        }
    </style>
    <script src="{{.Assets.ReactJS.URL}}"{{with .Assets.ReactJS.IntegrityAttr}} {{.}}{{end}}{{with .Assets.ReactJS.CrossOriginAttr}} {{.}}{{end}}{{with .NonceAttr}} {{.}}{{end}}></script>
    <script src="{{.Assets.ReactDOMJS.URL}}"{{with .Assets.ReactDOMJS.IntegrityAttr}} {{.}}{{end}}{{with .Assets.ReactDOMJS.CrossOriginAttr}} {{.}}{{end}}{{with .NonceAttr}} {{.}}{{end}}></script>
    <link rel="stylesheet" href="{{.Assets.GraphiQLCSS.URL}}"{{with .Assets.GraphiQLCSS.IntegrityAttr}} {{.}}{{end}}{{with .Assets.GraphiQLCSS.CrossOriginAttr}} {{.}}{{end}}{{with .NonceAttr}} {{.}}{{end}} />
    <link rel="stylesheet" href="{{.Assets.PluginExplorerCSS.URL}}"{{with .Assets.PluginExplorerCSS.IntegrityAttr}} {{.}}{{end}}{{with .Assets.PluginExplorerCSS.CrossOriginAttr}} {{.}}{{end}}{{with .NonceAttr}} {{.}}{{end}} />
    <link rel="shortcut icon" href="{{.Assets.Favicon.URL}}" />
</head>

<body>

<div id="graphiql">
    <div id="graphiql-loading">Loading…</div>
</div>

<script src="{{.Assets.GraphiQLJS.URL}}"{{with .Assets.GraphiQLJS.IntegrityAttr}} {{.}}{{end}}{{with .Assets.GraphiQLJS.CrossOriginAttr}} {{.}}{{end}}{{with .NonceAttr}} {{.}}{{end}}></script>
<script src="{{.Assets.PluginExplorerJS.URL}}"{{with .Assets.PluginExplorerJS.IntegrityAttr}} {{.}}{{end}}{{with .Assets.PluginExplorerJS.CrossOriginAttr}} {{.}}{{end}}{{with .NonceAttr}} {{.}}{{end}}></script>
<script{{with .NonceAttr}} {{.}}{{end}}>
    const fetcher = GraphiQL.createFetcher({
        url: {{.URL}},
        subscriptionUrl: {{.SubscriptionURL}},
{{- if .HasHeaders}}
        headers: {
{{- range .StaticHeaders}}
            {{.Name}}: {{.Value}},
{{- end}}
{{- if .CSRFToken}}
            {{.CSRFHeaderName}}: document.querySelector('meta[name="csrf-token"]')?.content ?? '',
{{- end}}
        },
{{- end}}
    });
    const explorer = GraphiQLPluginExplorer.explorerPlugin();

    function GraphiQLWithExplorer() {
        return React.createElement(GraphiQL, {
            fetcher,
            plugins: [
                explorer,
            ],
        });
    }

    ReactDOM.render(
        React.createElement(GraphiQLWithExplorer),
        document.getElementById('graphiql'),
    );
</script>

</body>
</html>
`

var compiledTemplate = template.Must(template.New("graphiql::index").Parse(DefaultTemplate))

// PageOptions configures the GraphiQL 4 HTML document produced by [RenderPage]
// and [WritePage]. Construct validated options with [NewPageOptions] or
// [DefaultPageOptions]. Sensitive fields (CSP nonce, CSRF token, and header
// values) are redacted in formatting, logging, and marshaling outputs.
//
// PHP equivalent: view data ($url, $subscriptionUrl) and customizations
// documented for views/index.blade.php.
type PageOptions struct {
	endpoint             EndpointURL
	subscriptionEndpoint SubscriptionURL
	title                string
	titleSet             bool
	lang                 string
	cspNonce             CSPNonce
	assets               Assets
	headers              map[string]string
	csrfToken            string
	csrfHeaderName       string
}

// PageOption configures a [PageOptions] value.
type PageOption func(*PageOptions) error

// DefaultPageOptions returns default GraphiQL page options pointing at
// "/graphql" with pinned CDN assets and SHA-384 Subresource Integrity hashes.
func DefaultPageOptions() PageOptions {
	return PageOptions{
		endpoint:       DefaultEndpoint(),
		title:          DefaultTitle,
		titleSet:       true,
		lang:           DefaultLang,
		assets:         DefaultAssets(),
		csrfHeaderName: DefaultCSRFHeaderName,
	}
}

// NewPageOptions builds and validates [PageOptions] from opts.
func NewPageOptions(opts ...PageOption) (PageOptions, error) {
	p := DefaultPageOptions()
	for _, opt := range opts {
		if opt == nil {
			continue
		}
		if err := opt(&p); err != nil {
			return PageOptions{}, err
		}
	}
	if err := p.Validate(); err != nil {
		return PageOptions{}, err
	}
	return p, nil
}

// WithEndpoint validates raw and sets the GraphQL HTTP endpoint URL.
func WithEndpoint(raw string) PageOption {
	return func(p *PageOptions) error {
		u, err := ParseEndpointURL(raw)
		if err != nil {
			return err
		}
		p.endpoint = u
		return nil
	}
}

// WithEndpointURL sets a pre-validated [EndpointURL].
func WithEndpointURL(u EndpointURL) PageOption {
	return func(p *PageOptions) error {
		parsed, err := ParseEndpointURL(u.String())
		if err != nil {
			return err
		}
		p.endpoint = parsed
		return nil
	}
}

// WithSubscriptionEndpoint validates raw and sets the GraphQL subscription
// endpoint URL. An empty string clears any previously configured subscription
// endpoint.
func WithSubscriptionEndpoint(raw string) PageOption {
	return func(p *PageOptions) error {
		if raw == "" {
			p.subscriptionEndpoint = SubscriptionURL{}
			return nil
		}
		u, err := ParseSubscriptionURL(raw)
		if err != nil {
			return err
		}
		p.subscriptionEndpoint = u
		return nil
	}
}

// WithSubscriptionURL sets a pre-validated [SubscriptionURL]. A zero value
// clears any previously configured subscription endpoint.
func WithSubscriptionURL(u SubscriptionURL) PageOption {
	return func(p *PageOptions) error {
		if u.IsZero() {
			p.subscriptionEndpoint = SubscriptionURL{}
			return nil
		}
		parsed, err := ParseSubscriptionURL(u.String())
		if err != nil {
			return err
		}
		p.subscriptionEndpoint = parsed
		return nil
	}
}

// WithTitle sets the HTML <title> text (HTML-escaped during rendering).
func WithTitle(title string) PageOption {
	return func(p *PageOptions) error {
		p.title = title
		p.titleSet = true
		return nil
	}
}

// WithLang validates and sets the <html lang="..."> language tag.
func WithLang(lang string) PageOption {
	return func(p *PageOptions) error {
		if err := ValidateLang(lang); err != nil {
			return err
		}
		p.lang = lang
		return nil
	}
}

// WithCSPNonce validates raw and sets the per-request Content Security Policy
// nonce applied to <style>, <link rel="stylesheet">, and <script> elements.
// Passing an empty string clears the nonce.
func WithCSPNonce(raw string) PageOption {
	return func(p *PageOptions) error {
		if raw == "" {
			p.cspNonce = CSPNonce{}
			return nil
		}
		nonce, err := ParseCSPNonce(raw)
		if err != nil {
			return err
		}
		p.cspNonce = nonce
		return nil
	}
}

// WithParsedCSPNonce sets a pre-validated [CSPNonce]. Passing the zero value
// clears the nonce.
func WithParsedCSPNonce(nonce CSPNonce) PageOption {
	return func(p *PageOptions) error {
		if nonce.IsZero() {
			p.cspNonce = CSPNonce{}
			return nil
		}
		parsed, err := ParseCSPNonce(nonce.Value())
		if err != nil {
			return err
		}
		p.cspNonce = parsed
		return nil
	}
}

// WithAssets replaces the asset descriptors after filling defaults and
// validating every asset URL, SRI hash, and crossorigin attribute.
func WithAssets(assets Assets) PageOption {
	return func(p *PageOptions) error {
		filled := assets.WithDefaults()
		if err := filled.Validate(); err != nil {
			return err
		}
		p.assets = filled
		return nil
	}
}

// WithHeader validates name and value and adds a static HTTP header to
// GraphiQL.createFetcher({ headers }). An existing header matching name ASCII
// case-insensitively is replaced so duplicate keys are never emitted.
func WithHeader(name, value string) PageOption {
	return func(p *PageOptions) error {
		if err := ValidateHeaderName(name); err != nil {
			return err
		}
		if err := ValidateHeaderValue(name, value); err != nil {
			return err
		}
		if p.headers == nil {
			p.headers = make(map[string]string)
		}
		for existing := range p.headers {
			if strings.EqualFold(existing, name) && existing != name {
				delete(p.headers, existing)
			}
		}
		p.headers[name] = value
		return nil
	}
}

// WithCSRFToken validates token and renders <meta name="csrf-token"> alongside
// the CSRF header in GraphiQL.createFetcher({ headers }). Passing an empty
// string clears the CSRF token.
func WithCSRFToken(token string) PageOption {
	return func(p *PageOptions) error {
		if token == "" {
			p.csrfToken = ""
			return nil
		}
		if err := ValidateCSRFToken(token); err != nil {
			return err
		}
		p.csrfToken = token
		return nil
	}
}

// WithCSRFHeaderName overrides the HTTP header name used when a CSRF token is
// configured (default: "X-CSRF-TOKEN").
func WithCSRFHeaderName(name string) PageOption {
	return func(p *PageOptions) error {
		if err := ValidateHeaderName(name); err != nil {
			return err
		}
		p.csrfHeaderName = name
		return nil
	}
}

// Endpoint returns the configured GraphQL HTTP endpoint URL.
func (p PageOptions) Endpoint() EndpointURL {
	if p.endpoint.IsZero() {
		return DefaultEndpoint()
	}
	return p.endpoint
}

// SubscriptionEndpoint returns the configured subscription URL (zero if unset).
func (p PageOptions) SubscriptionEndpoint() SubscriptionURL { return p.subscriptionEndpoint }

// Title returns the configured HTML <title> text.
func (p PageOptions) Title() string {
	if !p.titleSet && p.title == "" {
		return DefaultTitle
	}
	return p.title
}

// Lang returns the configured <html lang> tag.
func (p PageOptions) Lang() string {
	if p.lang == "" {
		return DefaultLang
	}
	return p.lang
}

// CSPNonce returns the configured [CSPNonce] (zero if unset).
func (p PageOptions) CSPNonce() CSPNonce { return p.cspNonce }

// Assets returns the configured [Assets] with defaults applied to zero slots.
func (p PageOptions) Assets() Assets { return p.assets.WithDefaults() }

// Headers returns a copy of the configured static fetcher headers.
func (p PageOptions) Headers() map[string]string {
	if len(p.headers) == 0 {
		return nil
	}
	return maps.Clone(p.headers)
}

// CSRFToken returns the configured CSRF token, or "" when unset.
func (p PageOptions) CSRFToken() string { return p.csrfToken }

// CSRFHeaderName returns the configured CSRF header name.
func (p PageOptions) CSRFHeaderName() string {
	if p.csrfHeaderName == "" {
		return DefaultCSRFHeaderName
	}
	return p.csrfHeaderName
}

// Validate checks every field of p after applying zero-value defaults.
func (p PageOptions) Validate() error {
	if _, err := ParseEndpointURL(p.Endpoint().String()); err != nil {
		return err
	}
	if !p.subscriptionEndpoint.IsZero() {
		if _, err := ParseSubscriptionURL(p.subscriptionEndpoint.String()); err != nil {
			return err
		}
	}
	if err := ValidateLang(p.Lang()); err != nil {
		return err
	}
	if !p.cspNonce.IsZero() {
		if _, err := ParseCSPNonce(p.cspNonce.Value()); err != nil {
			return err
		}
	}
	if err := p.Assets().Validate(); err != nil {
		return err
	}
	if err := ValidateHeaderName(p.CSRFHeaderName()); err != nil {
		return err
	}
	if p.csrfToken != "" {
		if err := ValidateCSRFToken(p.csrfToken); err != nil {
			return err
		}
	}
	for name, value := range p.headers {
		if err := ValidateHeaderName(name); err != nil {
			return err
		}
		if err := ValidateHeaderValue(name, value); err != nil {
			return err
		}
	}
	return nil
}

// String redacts CSPNonce, CSRFToken, header values, and endpoint URL
// credentials, queries, and fragments.
func (p PageOptions) String() string {
	headerNames := slices.Sorted(maps.Keys(p.headers))
	return fmt.Sprintf(
		"graphiql.PageOptions{Endpoint:%q, SubscriptionEndpoint:%q, Title:%q, Lang:%q, HasCSPNonce:%t, HeaderNames:%v, HasCSRFToken:%t, CSRFHeaderName:%q}",
		SanitizeURLForDiagnostics(p.Endpoint().String()),
		SanitizeURLForDiagnostics(p.subscriptionEndpoint.String()),
		p.Title(),
		p.Lang(),
		!p.cspNonce.IsZero(),
		headerNames,
		p.csrfToken != "",
		p.CSRFHeaderName(),
	)
}

// GoString redacts sensitive fields.
func (p PageOptions) GoString() string { return p.String() }

// Format writes the redacted representation for every fmt verb.
func (p PageOptions) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(p.String())) }

// LogValue redacts sensitive fields for slog records.
func (p PageOptions) LogValue() slog.Value { return slog.StringValue(p.String()) }

// MarshalText redacts sensitive fields.
func (p PageOptions) MarshalText() ([]byte, error) { return []byte(p.String()), nil }

// MarshalJSON redacts CSPNonce, CSRFToken, header values, and endpoint URL
// credentials, queries, and fragments.
func (p PageOptions) MarshalJSON() ([]byte, error) {
	headerNames := slices.Sorted(maps.Keys(p.headers))
	return json.Marshal(struct {
		Endpoint             string   `json:"endpoint"`
		SubscriptionEndpoint string   `json:"subscription_endpoint,omitempty"`
		Title                string   `json:"title"`
		Lang                 string   `json:"lang"`
		HasCSPNonce          bool     `json:"has_csp_nonce"`
		HeaderNames          []string `json:"header_names,omitempty"`
		HasCSRFToken         bool     `json:"has_csrf_token"`
		CSRFHeaderName       string   `json:"csrf_header_name"`
	}{
		Endpoint:             SanitizeURLForDiagnostics(p.Endpoint().String()),
		SubscriptionEndpoint: SanitizeURLForDiagnostics(p.subscriptionEndpoint.String()),
		Title:                p.Title(),
		Lang:                 p.Lang(),
		HasCSPNonce:          !p.cspNonce.IsZero(),
		HeaderNames:          headerNames,
		HasCSRFToken:         p.csrfToken != "",
		CSRFHeaderName:       p.CSRFHeaderName(),
	})
}

// HeaderEntry is a single ordered HTTP header name/value pair passed to
// [DefaultTemplate].
type HeaderEntry struct {
	// Name is the validated HTTP header name.
	Name string
	// Value is the validated HTTP header value (redacted in String/Format/LogValue/JSON).
	Value string
}

// String redacts Value so logging a HeaderEntry never exposes tokens.
func (h HeaderEntry) String() string {
	return fmt.Sprintf("HeaderEntry{Name:%q, Value:%s}", h.Name, redactedText)
}

// GoString redacts Value.
func (h HeaderEntry) GoString() string { return h.String() }

// Format writes the redacted representation for all fmt verbs.
func (h HeaderEntry) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(h.String())) }

// LogValue redacts Value for slog records.
func (h HeaderEntry) LogValue() slog.Value { return slog.StringValue(h.String()) }

// MarshalText redacts Value.
func (h HeaderEntry) MarshalText() ([]byte, error) { return []byte(h.String()), nil }

// MarshalJSON redacts Value.
func (h HeaderEntry) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}{
		Name:  h.Name,
		Value: redactedText,
	})
}

// TemplateAsset is the template-ready view of one [Asset].
type TemplateAsset struct {
	// URL is the validated script, stylesheet, or favicon URL.
	URL string
	// Integrity is the SRI hash attribute value, or "" when omitted.
	Integrity string
	// CrossOrigin is the crossorigin attribute value, or "" when omitted.
	CrossOrigin string
}

// IntegrityAttr returns a re-validated HTML integrity="..." attribute suitable
// for html/template tags, or an empty attribute when Integrity is unset or
// invalid.
func (a TemplateAsset) IntegrityAttr() template.HTMLAttr {
	h, err := ParseSRIHash(a.Integrity)
	if err != nil {
		return ""
	}
	return template.HTMLAttr(`integrity="` + h.String() + `"`)
}

// CrossOriginAttr returns a re-validated HTML crossorigin="..." attribute
// suitable for html/template tags, or an empty attribute when CrossOrigin is
// unset or invalid.
func (a TemplateAsset) CrossOriginAttr() template.HTMLAttr {
	c := CrossOrigin(a.CrossOrigin)
	if c == CrossOriginNone || !c.Valid() {
		return ""
	}
	return template.HTMLAttr(`crossorigin="` + c.String() + `"`)
}

// TemplateAssets holds the template-ready descriptors for all seven GraphiQL
// assets.
type TemplateAssets struct {
	// ReactJS is the React 18 UMD bundle descriptor.
	ReactJS TemplateAsset
	// ReactDOMJS is the ReactDOM 18 UMD bundle descriptor.
	ReactDOMJS TemplateAsset
	// GraphiQLCSS is the GraphiQL 4 stylesheet descriptor.
	GraphiQLCSS TemplateAsset
	// PluginExplorerCSS is the Plugin Explorer 4 stylesheet descriptor.
	PluginExplorerCSS TemplateAsset
	// Favicon is the GraphQL favicon descriptor (HTML SRI is omitted).
	Favicon TemplateAsset
	// GraphiQLJS is the GraphiQL 4 UMD bundle descriptor.
	GraphiQLJS TemplateAsset
	// PluginExplorerJS is the Plugin Explorer 4 UMD bundle descriptor.
	PluginExplorerJS TemplateAsset
}

// TemplateData is the validated data model executed against [DefaultTemplate]
// and passed to custom graphiql::index views. Sensitive fields (CSPNonce,
// CSRFToken, StaticHeaders values) are redacted in formatting, logging, and
// marshaling methods while remaining accessible to html/template rendering.
type TemplateData struct {
	// URL is the GraphQL HTTP endpoint URL (PHP view variable: $url).
	URL string
	// SubscriptionURL is the GraphQL subscription endpoint URL, or "" when unset
	// (PHP view variable: $subscriptionUrl).
	SubscriptionURL string
	// Title is the HTML <title> text.
	Title string
	// Lang is the HTML <html lang="..."> tag.
	Lang string
	// CSPNonce is the per-request Content Security Policy nonce, or "" when unset.
	CSPNonce string
	// Assets contains the resolved script, stylesheet, and favicon descriptors.
	Assets TemplateAssets
	// StaticHeaders holds ordered static fetcher headers excluding any header
	// superseded by CSRFHeaderName when CSRFToken is non-empty.
	StaticHeaders []HeaderEntry
	// CSRFToken is the optional CSRF token rendered into <meta name="csrf-token">.
	CSRFToken string
	// CSRFHeaderName is the HTTP header sent for CSRFToken.
	CSRFHeaderName string
	// HasHeaders reports whether StaticHeaders is non-empty or CSRFToken is set.
	HasHeaders bool
}

// NonceAttr returns a re-validated HTML nonce="..." attribute suitable for
// html/template tags, or an empty attribute when CSPNonce is unset or invalid.
func (d TemplateData) NonceAttr() template.HTMLAttr {
	nonce, err := ParseCSPNonce(d.CSPNonce)
	if err != nil {
		return ""
	}
	return template.HTMLAttr(`nonce="` + nonce.Value() + `"`)
}

// String redacts CSPNonce, CSRFToken, StaticHeaders values, and endpoint URL
// credentials, queries, and fragments.
func (d TemplateData) String() string {
	names := make([]string, len(d.StaticHeaders))
	for i, h := range d.StaticHeaders {
		names[i] = h.Name
	}
	return fmt.Sprintf(
		"graphiql.TemplateData{URL:%q, SubscriptionURL:%q, Title:%q, Lang:%q, HasCSPNonce:%t, HeaderNames:%v, HasCSRFToken:%t, CSRFHeaderName:%q}",
		SanitizeURLForDiagnostics(d.URL), SanitizeURLForDiagnostics(d.SubscriptionURL), d.Title, d.Lang, d.CSPNonce != "", names, d.CSRFToken != "", d.CSRFHeaderName,
	)
}

// GoString redacts sensitive fields.
func (d TemplateData) GoString() string { return d.String() }

// Format writes the redacted representation for all fmt verbs.
func (d TemplateData) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(d.String())) }

// LogValue redacts sensitive fields for slog records.
func (d TemplateData) LogValue() slog.Value { return slog.StringValue(d.String()) }

// MarshalText redacts sensitive fields.
func (d TemplateData) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// MarshalJSON redacts CSPNonce, CSRFToken, StaticHeaders values, and endpoint
// URL credentials, queries, and fragments.
func (d TemplateData) MarshalJSON() ([]byte, error) {
	names := make([]string, len(d.StaticHeaders))
	for i, h := range d.StaticHeaders {
		names[i] = h.Name
	}
	return json.Marshal(struct {
		URL             string   `json:"url"`
		SubscriptionURL string   `json:"subscription_url,omitempty"`
		Title           string   `json:"title"`
		Lang            string   `json:"lang"`
		HasCSPNonce     bool     `json:"has_csp_nonce"`
		HeaderNames     []string `json:"header_names,omitempty"`
		HasCSRFToken    bool     `json:"has_csrf_token"`
		CSRFHeaderName  string   `json:"csrf_header_name"`
	}{
		URL:             SanitizeURLForDiagnostics(d.URL),
		SubscriptionURL: SanitizeURLForDiagnostics(d.SubscriptionURL),
		Title:           d.Title,
		Lang:            d.Lang,
		HasCSPNonce:     d.CSPNonce != "",
		HeaderNames:     names,
		HasCSRFToken:    d.CSRFToken != "",
		CSRFHeaderName:  d.CSRFHeaderName,
	})
}

func toTemplateAsset(a Asset, htmlSRI bool) TemplateAsset {
	ta := TemplateAsset{URL: a.URL.String()}
	if htmlSRI {
		ta.Integrity = a.Integrity.String()
		ta.CrossOrigin = a.CrossOrigin.String()
	}
	return ta
}

// BuildTemplateData validates p and converts it into a [TemplateData] value
// suitable for executing [DefaultTemplate] or a custom html/template view.
func (p PageOptions) BuildTemplateData() (TemplateData, error) {
	if err := p.Validate(); err != nil {
		return TemplateData{}, err
	}

	assets := p.Assets()
	csrfHeader := p.CSRFHeaderName()
	var staticHeaders []HeaderEntry
	if len(p.headers) > 0 {
		names := slices.Sorted(maps.Keys(p.headers))
		for _, name := range names {
			if p.csrfToken != "" && strings.EqualFold(name, csrfHeader) {
				continue
			}
			staticHeaders = append(staticHeaders, HeaderEntry{
				Name:  name,
				Value: p.headers[name],
			})
		}
	}

	return TemplateData{
		URL:             p.Endpoint().String(),
		SubscriptionURL: p.subscriptionEndpoint.String(),
		Title:           p.Title(),
		Lang:            p.Lang(),
		CSPNonce:        p.cspNonce.Value(),
		Assets: TemplateAssets{
			ReactJS:           toTemplateAsset(assets.ReactJS, true),
			ReactDOMJS:        toTemplateAsset(assets.ReactDOMJS, true),
			GraphiQLCSS:       toTemplateAsset(assets.GraphiQLCSS, true),
			PluginExplorerCSS: toTemplateAsset(assets.PluginExplorerCSS, true),
			Favicon:           toTemplateAsset(assets.Favicon, false),
			GraphiQLJS:        toTemplateAsset(assets.GraphiQLJS, true),
			PluginExplorerJS:  toTemplateAsset(assets.PluginExplorerJS, true),
		},
		StaticHeaders:  staticHeaders,
		CSRFToken:      p.csrfToken,
		CSRFHeaderName: csrfHeader,
		HasHeaders:     len(staticHeaders) > 0 || p.csrfToken != "",
	}, nil
}

// RenderHTML constructs [PageOptions] from opts and renders the complete
// GraphiQL 4 HTML5 document using Go's html/template escaping.
//
// PHP equivalent: rendering graphiql::index (views/index.blade.php).
func RenderHTML(opts ...PageOption) (string, error) {
	p, err := NewPageOptions(opts...)
	if err != nil {
		return "", err
	}
	return RenderPage(p)
}

// RenderPage renders the complete GraphiQL 4 HTML5 document for p using Go's
// html/template escaping.
func RenderPage(p PageOptions) (string, error) {
	var buf bytes.Buffer
	buf.Grow(2048)
	if err := WritePage(&buf, p); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// WritePage validates p and writes the rendered GraphiQL 4 HTML5 document to w.
func WritePage(w io.Writer, p PageOptions) error {
	data, err := p.BuildTemplateData()
	if err != nil {
		return err
	}
	return compiledTemplate.Execute(w, data)
}
