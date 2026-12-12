package laravelgraphiql

import (
	"errors"
	"net/url"
	"strings"
)

// Sentinel errors returned by configuration, routing, asset resolution, and
// download operations. Callers can match them with [errors.Is].
var (
	// ErrInvalidConfig reports invalid package or route configuration.
	ErrInvalidConfig = errors.New("laravelgraphiql: invalid configuration")
	// ErrRouteNotFound reports that no configured GraphiQL route matches a path.
	ErrRouteNotFound = errors.New("laravelgraphiql: route not found")
	// ErrInsecureDownloadURL reports an asset download URL that is not an
	// absolute HTTPS URL when insecure HTTP downloads are disabled.
	ErrInsecureDownloadURL = errors.New("laravelgraphiql: insecure download URL")
	// ErrMissingIntegrityHash reports an asset configured without an SRI hash
	// while download integrity verification is enabled.
	ErrMissingIntegrityHash = errors.New("laravelgraphiql: missing SRI hash for download")
	// ErrDownloadFailed reports a network, timeout, or non-200 HTTP failure
	// during asset download.
	ErrDownloadFailed = errors.New("laravelgraphiql: asset download failed")
	// ErrDownloadTooLarge reports an asset download exceeding MaxDownloadBytes.
	ErrDownloadTooLarge = errors.New("laravelgraphiql: asset download exceeds size limit")
	// ErrRedirectBlocked reports an HTTP redirect rejected by download policy.
	ErrRedirectBlocked = errors.New("laravelgraphiql: redirect blocked during asset download")
	// ErrSymlinkViolation reports a symlink or non-directory/non-regular file
	// encountered beneath public/ during asset inspection or writing.
	ErrSymlinkViolation = errors.New("laravelgraphiql: symlink or unsafe filesystem entry under public/")
)

// SanitizeURLForDiagnostics removes userinfo, query parameters, and fragments
// from raw so error messages and logs never expose signed mirror tokens or
// embedded credentials.
func SanitizeURLForDiagnostics(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		base, _, _ := strings.Cut(raw, "?")
		base, _, _ = strings.Cut(base, "#")
		if scheme, rest, ok := strings.Cut(base, "://"); ok {
			if at := strings.IndexByte(rest, '@'); at >= 0 {
				slash := strings.IndexByte(rest, '/')
				if slash < 0 || at < slash {
					rest = rest[at+1:]
				}
			}
			return scheme + "://" + rest
		}
		return base
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return parsed.String()
}
