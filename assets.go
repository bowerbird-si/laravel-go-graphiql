// Provenance: ported from MLL\GraphiQL\GraphiQLAsset in
// mll-lab/laravel-graphiql v4.2.0 (MIT), using exact pinned CDN versions with
// verified SHA-384 Subresource Integrity digests and crossorigin="anonymous".

package graphiql

import "fmt"

// Local asset paths relative to public/, matching GraphiQLAsset::*_LOCAL_PATH.
const (
	// ReactJSLocalPath is the local path for the React 18 UMD bundle.
	// PHP equivalent: GraphiQLAsset::REACT_JS_LOCAL_PATH.
	ReactJSLocalPath = "vendor/graphiql/react.production.min.js"
	// ReactDOMJSLocalPath is the local path for the ReactDOM 18 UMD bundle.
	// PHP equivalent: GraphiQLAsset::REACT_DOM_JS_LOCAL_PATH.
	ReactDOMJSLocalPath = "vendor/graphiql/react-dom.production.min.js"
	// GraphiQLCSSLocalPath is the local path for the GraphiQL 4 stylesheet.
	// PHP equivalent: GraphiQLAsset::GRAPHIQL_CSS_LOCAL_PATH.
	GraphiQLCSSLocalPath = "vendor/graphiql/graphiql.css"
	// PluginExplorerCSSLocalPath is the local path for the Plugin Explorer 4 stylesheet.
	// PHP equivalent: GraphiQLAsset::PLUGIN_EXPLORER_CSS_LOCAL_PATH.
	PluginExplorerCSSLocalPath = "vendor/graphiql/graphiql-plugin-explorer.css"
	// FaviconLocalPath is the local path for the GraphQL favicon.
	// PHP equivalent: GraphiQLAsset::FAVICON_LOCAL_PATH.
	FaviconLocalPath = "vendor/graphiql/favicon.ico"
	// GraphiQLJSLocalPath is the local path for the GraphiQL 4 UMD bundle.
	// PHP equivalent: GraphiQLAsset::GRAPHIQL_JS_LOCAL_PATH.
	GraphiQLJSLocalPath = "vendor/graphiql/graphiql.js"
	// PluginExplorerJSLocalPath is the local path for the Plugin Explorer 4 UMD bundle.
	// PHP equivalent: GraphiQLAsset::PLUGIN_EXPLORER_JS_LOCAL_PATH.
	PluginExplorerJSLocalPath = "vendor/graphiql/graphiql-plugin-explorer.js"
)

// Pinned default CDN URLs and their verified SHA-384 Subresource Integrity
// digests.
const (
	// ReactJSCDNURL is the pinned CDN URL for react@18.3.1 UMD.
	ReactJSCDNURL = "https://cdn.jsdelivr.net/npm/react@18.3.1/umd/react.production.min.js"
	// ReactJSCDNSRI is the verified SHA-384 digest for [ReactJSCDNURL].
	ReactJSCDNSRI = "sha384-DGyLxAyjq0f9SPpVevD6IgztCFlnMF6oW/XQGmfe+IsZ8TqEiDrcHkMLKI6fiB/Z"

	// ReactDOMJSCDNURL is the pinned CDN URL for react-dom@18.3.1 UMD.
	ReactDOMJSCDNURL = "https://cdn.jsdelivr.net/npm/react-dom@18.3.1/umd/react-dom.production.min.js"
	// ReactDOMJSCDNSRI is the verified SHA-384 digest for [ReactDOMJSCDNURL].
	ReactDOMJSCDNSRI = "sha384-gTGxhz21lVGYNMcdJOyq01Edg0jhn/c22nsx0kyqP0TxaV5WVdsSH1fSDUf5YJj1"

	// GraphiQLCSSCDNURL is the pinned CDN URL for graphiql@4.1.2 stylesheet.
	GraphiQLCSSCDNURL = "https://cdn.jsdelivr.net/npm/graphiql@4.1.2/dist/style.css"
	// GraphiQLCSSCDNSRI is the verified SHA-384 digest for [GraphiQLCSSCDNURL].
	GraphiQLCSSCDNSRI = "sha384-1el1QShFBnnXTx9x/Cprg82hZWKt0ry29OAYIXt05swbi0KcZDFoj0CWguMpopJr"

	// PluginExplorerCSSCDNURL is the pinned CDN URL for @graphiql/plugin-explorer@4.0.6 stylesheet.
	PluginExplorerCSSCDNURL = "https://cdn.jsdelivr.net/npm/@graphiql/plugin-explorer@4.0.6/dist/style.css"
	// PluginExplorerCSSCDNSRI is the verified SHA-384 digest for [PluginExplorerCSSCDNURL].
	PluginExplorerCSSCDNSRI = "sha384-XffIsImDMwexX8UM/Bg3tss0MZOeQmZcnHzk0avUrw9ff0IQ2g9j7QLA6m2lz5D0"

	// FaviconCDNURL is the commit-pinned raw URL for the GraphQL favicon.
	FaviconCDNURL = "https://raw.githubusercontent.com/graphql/graphql.github.io/4152af78ff12aeb4e961a0a03e904b6f7aef2a2b/public/favicon.ico"
	// FaviconCDNSRI is the verified SHA-384 digest for [FaviconCDNURL], checked during downloads.
	FaviconCDNSRI = "sha384-92gmAnW7zW6OyrpOtJZRDDrEc3mGfL4o8ty6PhvYn2xdJlMBqkH4E1JrNiAaJmKe"

	// GraphiQLJSCDNURL is the pinned CDN URL for graphiql@4.1.2 UMD.
	GraphiQLJSCDNURL = "https://cdn.jsdelivr.net/npm/graphiql@4.1.2/dist/index.umd.js"
	// GraphiQLJSCDNSRI is the verified SHA-384 digest for [GraphiQLJSCDNURL].
	GraphiQLJSCDNSRI = "sha384-9XdHu7ajgGJziD4J1zNBKQ842Q/+zZfDv+ib1eMhZWBH6hPAs806x+Jbcf0yNO6B"

	// PluginExplorerJSCDNURL is the pinned CDN URL for @graphiql/plugin-explorer@4.0.6 UMD.
	PluginExplorerJSCDNURL = "https://cdn.jsdelivr.net/npm/@graphiql/plugin-explorer@4.0.6/dist/index.umd.js"
	// PluginExplorerJSCDNSRI is the verified SHA-384 digest for [PluginExplorerJSCDNURL].
	PluginExplorerJSCDNSRI = "sha384-gXYG2RCFRuAiKUaKTbKxOVlvr0U9z0D/V/l5jdvRSH46vQ+9cpkG2d3ByiggUYvD"
)

// CrossOrigin specifies the HTML crossorigin attribute on <script> and
// <link rel="stylesheet"> tags.
type CrossOrigin string

const (
	// CrossOriginNone omits the crossorigin attribute.
	CrossOriginNone CrossOrigin = ""
	// CrossOriginAnonymous emits crossorigin="anonymous".
	CrossOriginAnonymous CrossOrigin = "anonymous"
	// CrossOriginUseCredentials emits crossorigin="use-credentials".
	CrossOriginUseCredentials CrossOrigin = "use-credentials"
)

// Valid reports whether c is a supported crossorigin value.
func (c CrossOrigin) Valid() bool {
	return c == CrossOriginNone || c == CrossOriginAnonymous || c == CrossOriginUseCredentials
}

// String returns the HTML attribute value (or "" when omitted).
func (c CrossOrigin) String() string { return string(c) }

// AssetKind identifies one of the seven assets that make up the GraphiQL 4 page.
//
// PHP equivalent: the seven asset constants and methods on MLL\GraphiQL\GraphiQLAsset.
type AssetKind uint8

const (
	// AssetReactJS is the React 18 production UMD script (GraphiQLAsset::reactJS()).
	AssetReactJS AssetKind = iota + 1
	// AssetReactDOMJS is the ReactDOM 18 production UMD script (GraphiQLAsset::reactDOMJS()).
	AssetReactDOMJS
	// AssetGraphiQLCSS is the GraphiQL 4 stylesheet (GraphiQLAsset::graphiQLCSS()).
	AssetGraphiQLCSS
	// AssetPluginExplorerCSS is the Plugin Explorer 4 stylesheet (GraphiQLAsset::pluginExplorerCSS()).
	AssetPluginExplorerCSS
	// AssetGraphiQLJS is the GraphiQL 4 UMD script (GraphiQLAsset::graphiQLJS()).
	AssetGraphiQLJS
	// AssetPluginExplorerJS is the Plugin Explorer 4 UMD script (GraphiQLAsset::pluginExplorerJS()).
	AssetPluginExplorerJS
	// AssetFavicon is the GraphQL favicon (GraphiQLAsset::favicon()).
	AssetFavicon
)

// DownloadOrder returns all seven assets in the exact order used by PHP's
// DownloadAssetsCommand::handle().
func DownloadOrder() [7]AssetKind {
	return [7]AssetKind{
		AssetReactJS,
		AssetReactDOMJS,
		AssetGraphiQLCSS,
		AssetPluginExplorerCSS,
		AssetGraphiQLJS,
		AssetPluginExplorerJS,
		AssetFavicon,
	}
}

// LocalPath returns the relative path beneath public/ where this asset is
// stored locally (PHP: GraphiQLAsset::*_LOCAL_PATH).
func (k AssetKind) LocalPath() string {
	switch k {
	case AssetReactJS:
		return ReactJSLocalPath
	case AssetReactDOMJS:
		return ReactDOMJSLocalPath
	case AssetGraphiQLCSS:
		return GraphiQLCSSLocalPath
	case AssetPluginExplorerCSS:
		return PluginExplorerCSSLocalPath
	case AssetGraphiQLJS:
		return GraphiQLJSLocalPath
	case AssetPluginExplorerJS:
		return PluginExplorerJSLocalPath
	case AssetFavicon:
		return FaviconLocalPath
	default:
		return ""
	}
}

// SupportsHTMLSRI reports whether browsers enforce the HTML integrity attribute
// on the element that loads this asset. <script> and <link rel="stylesheet">
// support HTML SRI; <link rel="shortcut icon"> does not (its digest is still
// verified during local downloads).
func (k AssetKind) SupportsHTMLSRI() bool {
	return k != AssetFavicon && k.LocalPath() != ""
}

// String returns the canonical local path name for k.
func (k AssetKind) String() string { return k.LocalPath() }

// DefaultCDN returns the default pinned CDN [Asset] descriptor for k, including
// its verified SHA-384 digest.
func (k AssetKind) DefaultCDN() Asset {
	switch k {
	case AssetReactJS:
		return defaultAssets.ReactJS
	case AssetReactDOMJS:
		return defaultAssets.ReactDOMJS
	case AssetGraphiQLCSS:
		return defaultAssets.GraphiQLCSS
	case AssetPluginExplorerCSS:
		return defaultAssets.PluginExplorerCSS
	case AssetGraphiQLJS:
		return defaultAssets.GraphiQLJS
	case AssetPluginExplorerJS:
		return defaultAssets.PluginExplorerJS
	case AssetFavicon:
		return defaultAssets.Favicon
	default:
		return Asset{}
	}
}

// Asset describes a single script, stylesheet, or favicon resource with
// optional Subresource Integrity and CORS attributes.
type Asset struct {
	// URL is the validated script, stylesheet, or favicon URL.
	URL AssetURL
	// Integrity is the optional W3C Subresource Integrity digest.
	Integrity SRIHash
	// CrossOrigin is the optional HTML crossorigin attribute.
	CrossOrigin CrossOrigin
}

// NewAsset creates an [Asset] with no integrity or crossorigin attributes
// (for example, a same-origin local override).
func NewAsset(url AssetURL) Asset {
	return Asset{URL: url}
}

// NewAssetWithSRI creates an [Asset] carrying a verified [SRIHash] and
// [CrossOrigin] attribute.
func NewAssetWithSRI(url AssetURL, integrity SRIHash, crossorigin CrossOrigin) Asset {
	return Asset{
		URL:         url,
		Integrity:   integrity,
		CrossOrigin: crossorigin,
	}
}

// Validate checks that the asset has a valid URL and crossorigin setting.
func (a Asset) Validate() error {
	if a.URL.IsZero() {
		return &ValidationError{
			Sentinel: ErrInvalidAssetURL,
			Reason:   "asset URL must not be empty",
		}
	}
	if _, err := ParseAssetURL(a.URL.String()); err != nil {
		return err
	}
	if !a.Integrity.IsZero() {
		if _, err := ParseSRIHash(a.Integrity.String()); err != nil {
			return err
		}
	}
	if !a.CrossOrigin.Valid() {
		return &ValidationError{
			Sentinel: ErrInvalidCrossOrigin,
			Reason:   fmt.Sprintf("unsupported crossorigin value %q", a.CrossOrigin),
		}
	}
	return nil
}

// Assets holds all seven GraphiQL 4 browser assets.
//
// PHP equivalent: the seven asset accessors on MLL\GraphiQL\GraphiQLAsset.
type Assets struct {
	// ReactJS is the React 18 production UMD bundle (GraphiQLAsset::reactJS()).
	ReactJS Asset
	// ReactDOMJS is the ReactDOM 18 production UMD bundle (GraphiQLAsset::reactDOMJS()).
	ReactDOMJS Asset
	// GraphiQLCSS is the GraphiQL 4 stylesheet (GraphiQLAsset::graphiQLCSS()).
	GraphiQLCSS Asset
	// PluginExplorerCSS is the Plugin Explorer 4 stylesheet (GraphiQLAsset::pluginExplorerCSS()).
	PluginExplorerCSS Asset
	// Favicon is the GraphQL favicon (GraphiQLAsset::favicon()).
	Favicon Asset
	// GraphiQLJS is the GraphiQL 4 UMD bundle (GraphiQLAsset::graphiQLJS()).
	GraphiQLJS Asset
	// PluginExplorerJS is the Plugin Explorer 4 UMD bundle (GraphiQLAsset::pluginExplorerJS()).
	PluginExplorerJS Asset
}

var defaultAssets = Assets{
	ReactJS:           NewAssetWithSRI(MustParseAssetURL(ReactJSCDNURL), MustParseSRIHash(ReactJSCDNSRI), CrossOriginAnonymous),
	ReactDOMJS:        NewAssetWithSRI(MustParseAssetURL(ReactDOMJSCDNURL), MustParseSRIHash(ReactDOMJSCDNSRI), CrossOriginAnonymous),
	GraphiQLCSS:       NewAssetWithSRI(MustParseAssetURL(GraphiQLCSSCDNURL), MustParseSRIHash(GraphiQLCSSCDNSRI), CrossOriginAnonymous),
	PluginExplorerCSS: NewAssetWithSRI(MustParseAssetURL(PluginExplorerCSSCDNURL), MustParseSRIHash(PluginExplorerCSSCDNSRI), CrossOriginAnonymous),
	Favicon:           NewAssetWithSRI(MustParseAssetURL(FaviconCDNURL), MustParseSRIHash(FaviconCDNSRI), CrossOriginNone),
	GraphiQLJS:        NewAssetWithSRI(MustParseAssetURL(GraphiQLJSCDNURL), MustParseSRIHash(GraphiQLJSCDNSRI), CrossOriginAnonymous),
	PluginExplorerJS:  NewAssetWithSRI(MustParseAssetURL(PluginExplorerJSCDNURL), MustParseSRIHash(PluginExplorerJSCDNSRI), CrossOriginAnonymous),
}

// DefaultAssets returns all seven pinned CDN assets with verified SHA-384 SRI
// digests and crossorigin="anonymous" on scripts and stylesheets.
func DefaultAssets() Assets {
	return defaultAssets
}

// Get returns the [Asset] for kind and true, or the zero value and false for an
// unknown [AssetKind].
func (a Assets) Get(kind AssetKind) (Asset, bool) {
	switch kind {
	case AssetReactJS:
		return a.ReactJS, true
	case AssetReactDOMJS:
		return a.ReactDOMJS, true
	case AssetGraphiQLCSS:
		return a.GraphiQLCSS, true
	case AssetPluginExplorerCSS:
		return a.PluginExplorerCSS, true
	case AssetGraphiQLJS:
		return a.GraphiQLJS, true
	case AssetPluginExplorerJS:
		return a.PluginExplorerJS, true
	case AssetFavicon:
		return a.Favicon, true
	default:
		return Asset{}, false
	}
}

// Set replaces the [Asset] for kind and reports whether kind was valid.
func (a *Assets) Set(kind AssetKind, asset Asset) bool {
	switch kind {
	case AssetReactJS:
		a.ReactJS = asset
	case AssetReactDOMJS:
		a.ReactDOMJS = asset
	case AssetGraphiQLCSS:
		a.GraphiQLCSS = asset
	case AssetPluginExplorerCSS:
		a.PluginExplorerCSS = asset
	case AssetGraphiQLJS:
		a.GraphiQLJS = asset
	case AssetPluginExplorerJS:
		a.PluginExplorerJS = asset
	case AssetFavicon:
		a.Favicon = asset
	default:
		return false
	}
	return true
}

// WithDefaults fills any zero-valued asset slots from [DefaultAssets].
func (a Assets) WithDefaults() Assets {
	defaults := DefaultAssets()
	for _, kind := range DownloadOrder() {
		cur, _ := a.Get(kind)
		if cur.URL.IsZero() && cur.Integrity.IsZero() && cur.CrossOrigin == CrossOriginNone {
			def, _ := defaults.Get(kind)
			a.Set(kind, def)
		}
	}
	return a
}

// Validate checks every asset descriptor in a.
func (a Assets) Validate() error {
	for _, kind := range DownloadOrder() {
		asset, _ := a.Get(kind)
		if err := asset.Validate(); err != nil {
			return fmt.Errorf("%s: %w", kind.LocalPath(), err)
		}
	}
	return nil
}

// ResolveLocal returns a copy of a where any asset for which exists(localPath)
// returns true is replaced by NewAsset(localURL(localPath)), clearing
// cross-origin CDN SRI attributes for locally served files while keeping
// configured CDN assets (with SRI) for any asset not present locally.
//
// PHP equivalent: GraphiQLAsset::availableURL($local, $sourceURL) across all
// seven asset accessors.
func (a Assets) ResolveLocal(exists func(localPath string) bool, localURL func(localPath string) (AssetURL, error)) (Assets, error) {
	resolved := a.WithDefaults()
	for _, kind := range DownloadOrder() {
		localPath := kind.LocalPath()
		if exists != nil && exists(localPath) {
			u, err := localURL(localPath)
			if err != nil {
				return Assets{}, err
			}
			if _, err := ParseAssetURL(u.String()); err != nil {
				return Assets{}, err
			}
			resolved.Set(kind, NewAsset(u))
		}
	}
	return resolved, nil
}
