// Provenance: validated URL, CSP nonce, language tag, header, and local path
// types adapted from mll-lab/laravel-graphiql v4.2.0 (MIT).

package graphiql

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// DefaultEndpointURL is the default GraphQL HTTP endpoint URL ("/graphql").
	// PHP equivalent: config('graphiql.routes./graphiql.endpoint').
	DefaultEndpointURL = "/graphql"

	maxNonceLen       = 512
	maxLangLen        = 35
	maxHeaderNameLen  = 256
	maxHeaderValueLen = 8192
	maxCSRFTokenLen   = 4096
	redactedText      = "[REDACTED]"
	redactedURLText   = "[REDACTED URL]"
)

// SanitizeURLForDiagnostics removes userinfo, query parameters, and fragments
// from raw so logs, errors, and JSON/text diagnostics never expose signed
// endpoints or embedded credentials. Malformed or opaque inputs return a fixed
// placeholder rather than echoing any part of raw.
func SanitizeURLForDiagnostics(raw string) string {
	if raw == "" {
		return ""
	}
	if strings.TrimSpace(raw) != raw || hasControlByte(raw) {
		return redactedURLText
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" {
		return redactedURLText
	}
	// Reject ambiguous scheme-less inputs that do not start with a clean single "/".
	if parsed.Scheme == "" && (!strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, `/\`)) {
		return redactedURLText
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String()
}

// EndpointURL is a validated GraphQL HTTP endpoint URL.
//
// It accepts root-relative paths beginning with "/" (excluding protocol-relative
// "//" or "/\") and absolute "http://" or "https://" URLs, rejecting unsafe
// schemes such as "javascript:" or "data:" and ASCII control bytes.
//
// PHP equivalent: routes.<uri>.endpoint / GraphiQLController::maybeURL.
type EndpointURL struct {
	raw string
}

// ParseEndpointURL validates and constructs an [EndpointURL].
func ParseEndpointURL(raw string) (EndpointURL, error) {
	if err := validateHTTPOrRelative(raw, []string{"http", "https"}); err != nil {
		return EndpointURL{}, &ValidationError{
			Sentinel: ErrInvalidEndpointURL,
			Reason:   err.Error(),
		}
	}
	return EndpointURL{raw: raw}, nil
}

// MustParseEndpointURL parses raw as an [EndpointURL] and panics on error.
// It is intended for constant or test setup.
func MustParseEndpointURL(raw string) EndpointURL {
	u, err := ParseEndpointURL(raw)
	if err != nil {
		panic(err)
	}
	return u
}

// DefaultEndpoint returns the default GraphQL [EndpointURL] ("/graphql").
func DefaultEndpoint() EndpointURL {
	return EndpointURL{raw: DefaultEndpointURL}
}

// String returns the validated endpoint URL string.
func (u EndpointURL) String() string { return u.raw }

// IsZero reports whether u is the zero value.
func (u EndpointURL) IsZero() bool { return u.raw == "" }

// MarshalText encodes u as UTF-8 text.
func (u EndpointURL) MarshalText() ([]byte, error) {
	return []byte(u.raw), nil
}

// UnmarshalText validates and decodes u from UTF-8 text.
func (u *EndpointURL) UnmarshalText(text []byte) error {
	parsed, err := ParseEndpointURL(string(text))
	if err != nil {
		return err
	}
	*u = parsed
	return nil
}

// SubscriptionURL is a validated GraphQL subscription endpoint URL.
//
// It accepts root-relative paths beginning with "/" (excluding "//" or "/\")
// and absolute "ws://", "wss://", "http://", or "https://" URLs, rejecting
// unsafe schemes and ASCII control bytes.
//
// PHP equivalent: routes.<uri>.subscription-endpoint / GRAPHIQL_SUBSCRIPTION_ENDPOINT.
type SubscriptionURL struct {
	raw string
}

// ParseSubscriptionURL validates and constructs a [SubscriptionURL].
func ParseSubscriptionURL(raw string) (SubscriptionURL, error) {
	if err := validateHTTPOrRelative(raw, []string{"ws", "wss", "http", "https"}); err != nil {
		return SubscriptionURL{}, &ValidationError{
			Sentinel: ErrInvalidSubscriptionURL,
			Reason:   err.Error(),
		}
	}
	return SubscriptionURL{raw: raw}, nil
}

// MustParseSubscriptionURL parses raw as a [SubscriptionURL] and panics on error.
func MustParseSubscriptionURL(raw string) SubscriptionURL {
	u, err := ParseSubscriptionURL(raw)
	if err != nil {
		panic(err)
	}
	return u
}

// String returns the validated subscription URL string.
func (u SubscriptionURL) String() string { return u.raw }

// IsZero reports whether u is the zero value.
func (u SubscriptionURL) IsZero() bool { return u.raw == "" }

// MarshalText encodes u as UTF-8 text.
func (u SubscriptionURL) MarshalText() ([]byte, error) {
	return []byte(u.raw), nil
}

// UnmarshalText validates and decodes u from UTF-8 text.
func (u *SubscriptionURL) UnmarshalText(text []byte) error {
	parsed, err := ParseSubscriptionURL(string(text))
	if err != nil {
		return err
	}
	*u = parsed
	return nil
}

// AssetURL is a validated URL for a GraphiQL <script>, stylesheet <link>, or
// favicon asset.
//
// It accepts root-relative paths beginning with "/" (excluding "//" or "/\")
// and absolute "http://" or "https://" URLs, rejecting unsafe schemes and ASCII
// control bytes.
//
// PHP equivalent: return values of GraphiQLAsset::*().
type AssetURL struct {
	raw string
}

// ParseAssetURL validates and constructs an [AssetURL].
func ParseAssetURL(raw string) (AssetURL, error) {
	if err := validateHTTPOrRelative(raw, []string{"http", "https"}); err != nil {
		return AssetURL{}, &ValidationError{
			Sentinel: ErrInvalidAssetURL,
			Reason:   err.Error(),
		}
	}
	return AssetURL{raw: raw}, nil
}

// MustParseAssetURL parses raw as an [AssetURL] and panics on error.
func MustParseAssetURL(raw string) AssetURL {
	u, err := ParseAssetURL(raw)
	if err != nil {
		panic(err)
	}
	return u
}

// String returns the validated asset URL string.
func (u AssetURL) String() string { return u.raw }

// IsZero reports whether u is the zero value.
func (u AssetURL) IsZero() bool { return u.raw == "" }

// IsHTTPS reports whether u uses the "https://" scheme (case-insensitive).
func (u AssetURL) IsHTTPS() bool {
	return len(u.raw) >= 8 && strings.EqualFold(u.raw[:8], "https://")
}

// IsHTTP reports whether u uses the "http://" scheme (case-insensitive).
func (u AssetURL) IsHTTP() bool {
	return len(u.raw) >= 7 && strings.EqualFold(u.raw[:7], "http://")
}

// IsAbsolute reports whether u is an absolute "http://" or "https://" URL.
func (u AssetURL) IsAbsolute() bool {
	return u.raw != "" && !strings.HasPrefix(u.raw, "/")
}

// MarshalText encodes u as UTF-8 text.
func (u AssetURL) MarshalText() ([]byte, error) {
	return []byte(u.raw), nil
}

// UnmarshalText validates and decodes u from UTF-8 text.
func (u *AssetURL) UnmarshalText(text []byte) error {
	parsed, err := ParseAssetURL(string(text))
	if err != nil {
		return err
	}
	*u = parsed
	return nil
}

// CSPNonce is a validated Content Security Policy nonce applied to <style>,
// <link rel="stylesheet">, and <script> elements.
//
// It accepts non-empty ASCII token characters ([A-Za-z0-9+/=_-], up to 512
// bytes). Formatting, logging, and marshaling methods redact the nonce value.
type CSPNonce struct {
	raw string
}

// ParseCSPNonce validates and constructs a [CSPNonce].
func ParseCSPNonce(raw string) (CSPNonce, error) {
	if raw == "" {
		return CSPNonce{}, &ValidationError{
			Sentinel: ErrInvalidCSPNonce,
			Reason:   "nonce must not be empty",
		}
	}
	if len(raw) > maxNonceLen {
		return CSPNonce{}, &ValidationError{
			Sentinel: ErrInvalidCSPNonce,
			Reason:   fmt.Sprintf("nonce exceeds %d bytes", maxNonceLen),
		}
	}
	for i := range len(raw) {
		b := raw[i]
		if !isNonceByte(b) {
			return CSPNonce{}, &ValidationError{
				Sentinel: ErrInvalidCSPNonce,
				Reason:   "nonce may contain only ASCII base64/base64url characters ([A-Za-z0-9+/=_-])",
			}
		}
	}
	return CSPNonce{raw: raw}, nil
}

// Value returns the raw validated nonce string for HTML attribute rendering.
func (n CSPNonce) Value() string { return n.raw }

// IsZero reports whether n is the zero value.
func (n CSPNonce) IsZero() bool { return n.raw == "" }

// String redacts the nonce value so accidental printing never leaks it.
func (n CSPNonce) String() string {
	if n.raw == "" {
		return ""
	}
	return redactedText
}

// GoString redacts the nonce value.
func (n CSPNonce) GoString() string {
	return "graphiql.CSPNonce(" + redactedText + ")"
}

// Format writes the redacted representation for all fmt verbs.
func (n CSPNonce) Format(f fmt.State, _ rune) {
	if n.raw == "" {
		_, _ = f.Write([]byte("CSPNonce()"))
		return
	}
	_, _ = f.Write([]byte(redactedText))
}

// LogValue redacts the nonce value for slog records.
func (n CSPNonce) LogValue() slog.Value {
	if n.raw == "" {
		return slog.StringValue("")
	}
	return slog.StringValue(redactedText)
}

// MarshalText redacts the nonce value.
func (n CSPNonce) MarshalText() ([]byte, error) {
	if n.raw == "" {
		return nil, nil
	}
	return []byte(redactedText), nil
}

// MarshalJSON redacts the nonce value.
func (n CSPNonce) MarshalJSON() ([]byte, error) {
	if n.raw == "" {
		return []byte(`""`), nil
	}
	return json.Marshal(redactedText)
}

func isNonceByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') ||
		(b >= 'a' && b <= 'z') ||
		(b >= '0' && b <= '9') ||
		b == '+' || b == '/' || b == '=' || b == '_' || b == '-'
}

// ValidateLocalAssetPath checks that path is a clean relative slash-separated
// path beneath public/ (such as "vendor/graphiql/graphiql.js").
//
// It rejects empty paths, leading slashes, backslashes, ASCII control bytes,
// empty segments, "." or ".." traversal components, and colons.
//
// PHP equivalent: the $path parameter of GraphiQLAsset::publicPath($path).
func ValidateLocalAssetPath(path string) (string, error) {
	fail := func(reason string) error {
		return &ValidationError{
			Sentinel: ErrInvalidLocalAssetPath,
			Reason:   reason,
		}
	}
	if path == "" {
		return "", fail("local asset path must not be empty")
	}
	if strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`) {
		return "", fail("local asset path must be relative, without a leading slash")
	}
	if strings.Contains(path, `\`) {
		return "", fail(`local asset path must use "/" separators, not "\"`)
	}
	if !utf8.ValidString(path) {
		return "", fail("local asset path must be valid UTF-8")
	}
	if hasControlByte(path) {
		return "", fail("local asset path must not contain control characters")
	}
	for seg := range strings.SplitSeq(path, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fail(`local asset path must not contain empty, ".", or ".." segments`)
		}
		if strings.ContainsRune(seg, ':') {
			return "", fail(`local asset path segments must not contain ":"`)
		}
	}
	return path, nil
}

// ValidateLang validates an HTML lang attribute tag (such as "en" or "en-US").
func ValidateLang(lang string) error {
	if lang == "" || len(lang) > maxLangLen {
		return &ValidationError{
			Sentinel: ErrInvalidLang,
			Reason:   fmt.Sprintf("lang must be 1..=%d ASCII characters", maxLangLen),
		}
	}
	if strings.HasPrefix(lang, "-") || strings.HasSuffix(lang, "-") || strings.Contains(lang, "--") {
		return &ValidationError{
			Sentinel: ErrInvalidLang,
			Reason:   "lang must be a BCP-47 style ASCII tag containing only letters, digits, and single hyphens",
		}
	}
	for i := range len(lang) {
		b := lang[i]
		isAlnum := (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9')
		if !isAlnum && b != '-' {
			return &ValidationError{
				Sentinel: ErrInvalidLang,
				Reason:   "lang must be a BCP-47 style ASCII tag containing only letters, digits, and single hyphens",
			}
		}
	}
	return nil
}

// ValidateHeaderName validates an HTTP header name against RFC 9110 token rules.
func ValidateHeaderName(name string) error {
	if name == "" {
		return &ValidationError{
			Sentinel: ErrInvalidHeaderName,
			Reason:   "header name must not be empty",
		}
	}
	if len(name) > maxHeaderNameLen {
		return &ValidationError{
			Sentinel: ErrInvalidHeaderName,
			Reason:   fmt.Sprintf("header name exceeds %d bytes", maxHeaderNameLen),
		}
	}
	for i := range len(name) {
		if !isTokenByte(name[i]) {
			return &ValidationError{
				Sentinel: ErrInvalidHeaderName,
				Reason:   "header name must contain only valid HTTP token characters",
			}
		}
	}
	return nil
}

// ValidateHeaderValue checks that value contains no forbidden ASCII control
// bytes (CR, LF, NUL, or other CTLs other than HTAB). The header value is never
// echoed in the returned error.
func ValidateHeaderValue(name, value string) error {
	if !utf8.ValidString(value) {
		return &ValidationError{
			Sentinel: ErrInvalidHeaderValue,
			Field:    name,
			Reason:   "header value must be valid UTF-8",
		}
	}
	if len(value) > maxHeaderValueLen {
		return &ValidationError{
			Sentinel: ErrInvalidHeaderValue,
			Field:    name,
			Reason:   fmt.Sprintf("header value exceeds %d bytes", maxHeaderValueLen),
		}
	}
	for i := range len(value) {
		b := value[i]
		if (b < 0x20 && b != '\t') || b == 0x7f {
			return &ValidationError{
				Sentinel: ErrInvalidHeaderValue,
				Field:    name,
				Reason:   "header value must not contain CR, LF, NUL, or other ASCII control characters",
			}
		}
	}
	return nil
}

// ValidateCSRFToken checks that token is non-empty, within length limits, and
// free of ASCII control characters. The token is never echoed in errors.
func ValidateCSRFToken(token string) error {
	if token == "" {
		return &ValidationError{
			Sentinel: ErrInvalidCSRFToken,
			Reason:   "CSRF token must not be empty",
		}
	}
	if !utf8.ValidString(token) {
		return &ValidationError{
			Sentinel: ErrInvalidCSRFToken,
			Reason:   "CSRF token must be valid UTF-8",
		}
	}
	if len(token) > maxCSRFTokenLen {
		return &ValidationError{
			Sentinel: ErrInvalidCSRFToken,
			Reason:   fmt.Sprintf("CSRF token exceeds %d bytes", maxCSRFTokenLen),
		}
	}
	if hasControlByte(token) {
		return &ValidationError{
			Sentinel: ErrInvalidCSRFToken,
			Reason:   "CSRF token must not contain ASCII control characters",
		}
	}
	return nil
}

func validateHTTPOrRelative(raw string, allowedSchemes []string) error {
	if raw == "" {
		return fmt.Errorf("URL must not be empty")
	}
	if !utf8.ValidString(raw) {
		return fmt.Errorf("URL must be valid UTF-8")
	}
	if strings.TrimSpace(raw) != raw {
		return fmt.Errorf("URL must not have leading or trailing whitespace")
	}
	if hasControlByte(raw) {
		return fmt.Errorf("URL must not contain ASCII control characters")
	}
	if strings.HasPrefix(raw, "/") {
		if strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, `/\`) {
			return fmt.Errorf(`protocol-relative URLs ("//" or "/\") are not allowed`)
		}
		return nil
	}

	schemePart, afterColon, ok := strings.Cut(raw, ":")
	if !ok {
		return fmt.Errorf(`must be a root-relative path starting with "/" or an absolute URL`)
	}
	afterSlashes, ok := strings.CutPrefix(afterColon, "//")
	if !ok {
		return fmt.Errorf(`absolute URL must use "://" authority syntax`)
	}
	if afterSlashes == "" || strings.HasPrefix(afterSlashes, "/") || strings.HasPrefix(afterSlashes, `\`) {
		return fmt.Errorf(`absolute URL must include an explicit host after "://"`)
	}
	authority := afterSlashes
	if idx := strings.IndexAny(authority, "/?#"); idx >= 0 {
		authority = authority[:idx]
	}
	if strings.ContainsAny(authority, `\ `) || strings.Contains(authority, "\t") {
		return fmt.Errorf("absolute URL authority contains invalid characters")
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("must be a root-relative path or valid URL")
	}
	if parsed.Opaque != "" {
		return fmt.Errorf(`absolute URL must use "://" authority syntax`)
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != strings.ToLower(schemePart) {
		return fmt.Errorf("invalid URL scheme")
	}
	allowed := false
	for _, s := range allowedSchemes {
		if scheme == s {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("disallowed URL scheme; allowed schemes are %s", strings.Join(allowedSchemes, ", "))
	}
	host := parsed.Hostname()
	if host == "" {
		return fmt.Errorf("absolute URL must include a host")
	}
	if strings.ContainsAny(parsed.Host, " \t\\") {
		return fmt.Errorf("absolute URL host contains invalid characters")
	}
	if portStr := parsed.Port(); portStr != "" {
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("absolute URL port is out of range")
		}
	}
	return nil
}

func hasControlByte(s string) bool {
	for i := range len(s) {
		b := s[i]
		if b < 0x20 || b == 0x7f {
			return true
		}
	}
	return false
}

func isTokenByte(b byte) bool {
	if (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') {
		return true
	}
	switch b {
	case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
		return true
	}
	return false
}
