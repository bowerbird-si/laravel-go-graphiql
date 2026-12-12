// Provenance: W3C Subresource Integrity (sha256, sha384, sha512) parsing,
// computation, and constant-time verification for laravel-go-graphiql.

package graphiql

import (
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
)

// SRIAlgorithm identifies a supported W3C Subresource Integrity hash algorithm.
type SRIAlgorithm uint8

const (
	// SHA256 identifies SHA-256 ("sha256-...", 32-byte digest).
	SHA256 SRIAlgorithm = iota + 1
	// SHA384 identifies SHA-384 ("sha384-...", 48-byte digest).
	SHA384
	// SHA512 identifies SHA-512 ("sha512-...", 64-byte digest).
	SHA512
)

// Prefix returns the lowercase SRI algorithm prefix ("sha256", "sha384", or
// "sha512"), or "" for an unknown algorithm.
func (a SRIAlgorithm) Prefix() string {
	switch a {
	case SHA256:
		return "sha256"
	case SHA384:
		return "sha384"
	case SHA512:
		return "sha512"
	default:
		return ""
	}
}

// DigestLen returns the expected raw digest byte length, or 0 for an unknown
// algorithm.
func (a SRIAlgorithm) DigestLen() int {
	switch a {
	case SHA256:
		return sha256.Size
	case SHA384:
		return sha512.Size384
	case SHA512:
		return sha512.Size
	default:
		return 0
	}
}

func (a SRIAlgorithm) encodedDigestLen() int {
	n := a.DigestLen()
	if n == 0 {
		return 0
	}
	return base64.StdEncoding.EncodedLen(n)
}

// String returns the algorithm's SRI prefix.
func (a SRIAlgorithm) String() string { return a.Prefix() }

// SRIHash is a validated W3C Subresource Integrity digest ("sha256-...",
// "sha384-...", or "sha512-...").
type SRIHash struct {
	algorithm SRIAlgorithm
	digest    [sha512.Size]byte
	digestLen int
	formatted string
}

// ParseSRIHash parses and validates a canonical W3C SRI hash string of the form
// "<algorithm>-<standard-base64>".
//
// It rejects unknown algorithms, whitespace, non-standard base64 alphabets,
// wrong digest lengths, and non-canonical base64 encodings.
func ParseSRIHash(raw string) (SRIHash, error) {
	algStr, b64, ok := strings.Cut(raw, "-")
	if !ok {
		return SRIHash{}, &ValidationError{
			Sentinel: ErrInvalidSRIHash,
			Reason:   `expected "<algorithm>-<base64>" (for example "sha384-...")`,
		}
	}

	var alg SRIAlgorithm
	switch algStr {
	case "sha256":
		alg = SHA256
	case "sha384":
		alg = SHA384
	case "sha512":
		alg = SHA512
	default:
		return SRIHash{}, &ValidationError{
			Sentinel: ErrInvalidSRIHash,
			Reason:   fmt.Sprintf("unsupported algorithm %q; expected sha256, sha384, or sha512", algStr),
		}
	}

	if b64 == "" {
		return SRIHash{}, &ValidationError{
			Sentinel: ErrInvalidSRIHash,
			Reason:   "digest must be standard base64 with no whitespace",
		}
	}
	if len(b64) != alg.encodedDigestLen() {
		return SRIHash{}, &ValidationError{
			Sentinel: ErrInvalidSRIHash,
			Reason:   fmt.Sprintf("%s base64 digest must be %d characters", alg.Prefix(), alg.encodedDigestLen()),
		}
	}
	for i := range len(b64) {
		b := b64[i]
		valid := (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '+' || b == '/' || b == '='
		if !valid {
			return SRIHash{}, &ValidationError{
				Sentinel: ErrInvalidSRIHash,
				Reason:   "digest must be standard base64 with no whitespace",
			}
		}
	}

	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return SRIHash{}, &ValidationError{
			Sentinel: ErrInvalidSRIHash,
			Reason:   fmt.Sprintf("invalid base64 digest: %v", err),
		}
	}
	if len(decoded) != alg.DigestLen() {
		return SRIHash{}, &ValidationError{
			Sentinel: ErrInvalidSRIHash,
			Reason:   fmt.Sprintf("%s digest must decode to %d bytes, got %d", alg.Prefix(), alg.DigestLen(), len(decoded)),
		}
	}

	canonical := alg.Prefix() + "-" + base64.StdEncoding.EncodeToString(decoded)
	if canonical != raw {
		return SRIHash{}, &ValidationError{
			Sentinel: ErrInvalidSRIHash,
			Reason:   "base64 digest is not canonically encoded",
		}
	}

	var out SRIHash
	out.algorithm = alg
	out.digestLen = len(decoded)
	copy(out.digest[:], decoded)
	out.formatted = canonical
	return out, nil
}

// MustParseSRIHash parses raw as an [SRIHash] and panics on error.
func MustParseSRIHash(raw string) SRIHash {
	h, err := ParseSRIHash(raw)
	if err != nil {
		panic(err)
	}
	return h
}

// ComputeSRIHash computes an [SRIHash] over data using algorithm.
func ComputeSRIHash(algorithm SRIAlgorithm, data []byte) (SRIHash, error) {
	var out SRIHash
	out.algorithm = algorithm
	switch algorithm {
	case SHA256:
		sum := sha256.Sum256(data)
		out.digestLen = len(sum)
		copy(out.digest[:], sum[:])
	case SHA384:
		sum := sha512.Sum384(data)
		out.digestLen = len(sum)
		copy(out.digest[:], sum[:])
	case SHA512:
		sum := sha512.Sum512(data)
		out.digestLen = len(sum)
		copy(out.digest[:], sum[:])
	default:
		return SRIHash{}, &ValidationError{
			Sentinel: ErrInvalidSRIHash,
			Reason:   "unsupported SRI algorithm",
		}
	}
	out.formatted = algorithm.Prefix() + "-" + base64.StdEncoding.EncodeToString(out.digest[:out.digestLen])
	return out, nil
}

// Verify checks that data matches h using constant-time digest comparison.
// On mismatch it returns an [*IntegrityError] wrapping [ErrIntegrityMismatch].
func (h SRIHash) Verify(assetName string, data []byte) error {
	if h.IsZero() {
		return &ValidationError{
			Sentinel: ErrInvalidSRIHash,
			Reason:   "cannot verify against an empty SRI hash",
		}
	}
	actual, err := ComputeSRIHash(h.algorithm, data)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(h.digest[:h.digestLen], actual.digest[:actual.digestLen]) == 1 {
		return nil
	}
	return &IntegrityError{
		Asset:    assetName,
		Expected: h.formatted,
		Actual:   actual.formatted,
	}
}

// Algorithm returns the digest's [SRIAlgorithm].
func (h SRIHash) Algorithm() SRIAlgorithm { return h.algorithm }

// String returns the canonical "<algorithm>-<base64>" attribute value.
func (h SRIHash) String() string { return h.formatted }

// IsZero reports whether h is the zero value.
func (h SRIHash) IsZero() bool { return h.formatted == "" }

// Equal reports whether h and other carry the same algorithm and digest bytes
// using constant-time comparison.
func (h SRIHash) Equal(other SRIHash) bool {
	if h.algorithm != other.algorithm || h.digestLen != other.digestLen {
		return false
	}
	if h.digestLen == 0 {
		return h.formatted == other.formatted
	}
	return subtle.ConstantTimeCompare(h.digest[:h.digestLen], other.digest[:other.digestLen]) == 1
}

// MarshalText encodes h as UTF-8 text.
func (h SRIHash) MarshalText() ([]byte, error) {
	return []byte(h.formatted), nil
}

// UnmarshalText validates and decodes h from UTF-8 text.
func (h *SRIHash) UnmarshalText(text []byte) error {
	parsed, err := ParseSRIHash(string(text))
	if err != nil {
		return err
	}
	*h = parsed
	return nil
}
