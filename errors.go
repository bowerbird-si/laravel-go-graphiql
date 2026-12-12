package graphiql

import (
	"errors"
	"fmt"
)

// Sentinel errors returned by validation, SRI verification, and rendering
// helpers. Callers can match them with [errors.Is].
var (
	// ErrInvalidEndpointURL reports an empty, malformed, or disallowed GraphQL
	// HTTP endpoint URL.
	ErrInvalidEndpointURL = errors.New("graphiql: invalid endpoint URL")
	// ErrInvalidSubscriptionURL reports an empty, malformed, or disallowed
	// GraphQL subscription endpoint URL.
	ErrInvalidSubscriptionURL = errors.New("graphiql: invalid subscription URL")
	// ErrInvalidAssetURL reports an empty, malformed, or disallowed asset URL.
	ErrInvalidAssetURL = errors.New("graphiql: invalid asset URL")
	// ErrInvalidSRIHash reports a malformed or unsupported Subresource
	// Integrity digest.
	ErrInvalidSRIHash = errors.New("graphiql: invalid SRI hash")
	// ErrIntegrityMismatch reports that downloaded or supplied bytes did not
	// match the expected Subresource Integrity digest.
	ErrIntegrityMismatch = errors.New("graphiql: SRI integrity mismatch")
	// ErrInvalidCSPNonce reports an empty, oversized, or syntactically invalid
	// Content Security Policy nonce.
	ErrInvalidCSPNonce = errors.New("graphiql: invalid CSP nonce")
	// ErrInvalidLang reports an invalid HTML lang attribute tag.
	ErrInvalidLang = errors.New("graphiql: invalid HTML lang tag")
	// ErrInvalidHeaderName reports an invalid HTTP header name token.
	ErrInvalidHeaderName = errors.New("graphiql: invalid HTTP header name")
	// ErrInvalidHeaderValue reports an HTTP header value containing forbidden
	// control characters.
	ErrInvalidHeaderValue = errors.New("graphiql: invalid HTTP header value")
	// ErrInvalidCSRFToken reports an empty or control-character-bearing CSRF
	// token.
	ErrInvalidCSRFToken = errors.New("graphiql: invalid CSRF token")
	// ErrInvalidLocalAssetPath reports a local asset path that is empty,
	// absolute, contains traversal segments, or uses invalid characters.
	ErrInvalidLocalAssetPath = errors.New("graphiql: invalid local asset path")
	// ErrInvalidCrossOrigin reports an unsupported HTML crossorigin value.
	ErrInvalidCrossOrigin = errors.New("graphiql: invalid crossorigin attribute")
)

// ValidationError describes why a configuration or page option value failed
// validation. Secret-bearing fields (such as CSP nonces, CSRF tokens, and
// header values) are never included in the error text.
type ValidationError struct {
	// Sentinel is the package sentinel error wrapped by this failure.
	Sentinel error
	// Field names the field or option that failed validation, when applicable.
	Field string
	// Reason explains why validation failed.
	Reason string
}

// Error formats the validation failure without exposing sensitive values.
func (e *ValidationError) Error() string {
	if e.Field != "" {
		return fmt.Sprintf("%s (%s): %s", e.Sentinel.Error(), e.Field, e.Reason)
	}
	return fmt.Sprintf("%s: %s", e.Sentinel.Error(), e.Reason)
}

// Unwrap returns the underlying sentinel error for [errors.Is].
func (e *ValidationError) Unwrap() error {
	return e.Sentinel
}

// IntegrityError reports a Subresource Integrity digest mismatch.
type IntegrityError struct {
	// Asset names the asset whose bytes failed verification.
	Asset string
	// Expected is the configured canonical SRI digest.
	Expected string
	// Actual is the digest computed from the supplied bytes.
	Actual string
}

// Error formats the integrity mismatch message.
func (e *IntegrityError) Error() string {
	return fmt.Sprintf("%s for %q: expected %s, got %s", ErrIntegrityMismatch.Error(), e.Asset, e.Expected, e.Actual)
}

// Unwrap returns [ErrIntegrityMismatch] for [errors.Is].
func (e *IntegrityError) Unwrap() error {
	return ErrIntegrityMismatch
}
