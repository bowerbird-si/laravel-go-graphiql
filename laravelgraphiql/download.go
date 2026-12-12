// Provenance: ported from src/DownloadAssetsCommand.php in
// mll-lab/laravel-graphiql v4.2.0 (MIT), with mandatory SRI preflight, HTTPS
// enforcement, fail-closed redirect handling, whole-attempt deadlines, per-file
// size limits, constant-time SRI verification, and symlink-safe atomic writes.

package laravelgraphiql

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"go.laravel.com/console"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

const (
	maxRedirectHops = 5
	maxTempAttempts = 16
)

// DownloadedAsset records metadata for one file written by [DownloadAssets].
type DownloadedAsset struct {
	// Kind identifies which of the seven GraphiQL assets was downloaded.
	Kind graphiql.AssetKind
	// SourceURL is the sanitized remote URL (userinfo, query, and fragment stripped).
	SourceURL string
	// Destination is the filesystem path written beneath <basePath>/public/.
	Destination string
	// BytesWritten is the exact byte count written.
	BytesWritten int
	// VerifiedSRI is the verified SRI digest when integrity verification was enabled.
	VerifiedSRI graphiql.SRIHash
}

// DownloadReport summarizes all assets written by [DownloadAssets].
type DownloadReport struct {
	// Files contains all seven downloaded assets in [graphiql.DownloadOrder].
	Files []DownloadedAsset
}

// DownloadAssets downloads all seven GraphiQL assets into
// <basePath>/public/vendor/graphiql/ in PHP's exact order.
//
// Before making any network request or modifying disk, it preflights all seven
// configured asset URLs and SRI hashes. Each download enforces HTTPS (unless
// [Config.AllowInsecureDownloadHTTP] is set), refuses redirects unless the
// target host is in [Config.AllowedDownloadRedirectHosts] (capped at 5 hops),
// applies a whole-attempt deadline covering connect, headers, and full body
// transfer, caps response size at [Config.MaxDownloadBytes], verifies the SRI
// digest in constant time (unless [Config.InsecureSkipDownloadIntegrity] is
// set), and writes atomically through symlink-checked [os.Root] handles.
//
// PHP equivalent: DownloadAssetsCommand::handle().
func DownloadAssets(ctx context.Context, cfg Config, basePath string) (*DownloadReport, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(basePath) == "" {
		return nil, fmt.Errorf("%w: basePath must not be empty", ErrInvalidConfig)
	}
	assets := cfg.Assets.WithDefaults()
	if err := preflightAssets(cfg, assets); err != nil {
		return nil, err
	}

	client := buildDownloadClient(cfg)
	order := graphiql.DownloadOrder()
	files := make([]DownloadedAsset, 0, len(order))

	for _, kind := range order {
		asset, _ := assets.Get(kind)
		downloaded, err := downloadSingleAsset(ctx, client, cfg, basePath, kind, asset)
		if err != nil {
			return nil, err
		}
		files = append(files, downloaded)
	}

	return &DownloadReport{Files: files}, nil
}

type redirectPolicyError struct {
	sentinel error
	reason   string
}

func (e *redirectPolicyError) Error() string {
	return e.sentinel.Error() + ": " + e.reason
}

func (e *redirectPolicyError) Unwrap() error {
	return e.sentinel
}

func preflightAssets(cfg Config, assets graphiql.Assets) error {
	for _, kind := range graphiql.DownloadOrder() {
		localPath := kind.LocalPath()
		if _, err := graphiql.ValidateLocalAssetPath(localPath); err != nil {
			return err
		}
		asset, _ := assets.Get(kind)
		schemeAllowed := asset.URL.IsHTTPS() || (cfg.AllowInsecureDownloadHTTP && asset.URL.IsHTTP())
		if !asset.URL.IsAbsolute() || !schemeAllowed {
			return fmt.Errorf("%w: %s (%s)", ErrInsecureDownloadURL, localPath, SanitizeURLForDiagnostics(asset.URL.String()))
		}
		if !cfg.InsecureSkipDownloadIntegrity && asset.Integrity.IsZero() {
			return fmt.Errorf("%w: %s has no configured SRI hash", ErrMissingIntegrityHash, localPath)
		}
	}
	return nil
}

func buildDownloadClient(cfg Config) *http.Client {
	var client http.Client
	if cfg.DownloadHTTPClient != nil {
		client = *cfg.DownloadHTTPClient
	}
	// Never inherit a cookie jar so cookies cannot be replayed across asset
	// requests or redirects.
	client.Jar = nil
	// Timeout is enforced per attempt via context.WithTimeout so the deadline
	// covers redirects and full body reads cleanly.
	client.Timeout = 0

	allowedHosts := make([]string, len(cfg.AllowedDownloadRedirectHosts))
	for i, h := range cfg.AllowedDownloadRedirectHosts {
		allowedHosts[i] = strings.ToLower(h)
	}
	allowHTTP := cfg.AllowInsecureDownloadHTTP

	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(allowedHosts) == 0 {
			return &redirectPolicyError{
				sentinel: ErrRedirectBlocked,
				reason:   "HTTP redirects are disabled during GraphiQL asset downloads",
			}
		}
		if len(via) > maxRedirectHops {
			return &redirectPolicyError{
				sentinel: ErrRedirectBlocked,
				reason:   fmt.Sprintf("exceeded %d redirect hops", maxRedirectHops),
			}
		}
		scheme := strings.ToLower(req.URL.Scheme)
		if !allowHTTP && scheme != "https" {
			return &redirectPolicyError{
				sentinel: ErrInsecureDownloadURL,
				reason:   "refusing redirect to non-HTTPS URL",
			}
		}
		if allowHTTP && scheme != "https" && scheme != "http" {
			return &redirectPolicyError{
				sentinel: ErrInsecureDownloadURL,
				reason:   "refusing redirect to non-HTTP(S) URL",
			}
		}
		host := strings.ToLower(req.URL.Hostname())
		if host == "" {
			return &redirectPolicyError{
				sentinel: ErrRedirectBlocked,
				reason:   "refusing redirect without host",
			}
		}
		permitted := false
		for _, allowed := range allowedHosts {
			if host == allowed {
				permitted = true
				break
			}
		}
		if !permitted {
			return &redirectPolicyError{
				sentinel: ErrRedirectBlocked,
				reason:   "redirect target host is outside AllowedDownloadRedirectHosts",
			}
		}
		// Strip referer, credentials, cookies, and URL userinfo before
		// following an allowlisted redirect.
		req.URL.User = nil
		req.Header.Del("Referer")
		req.Header.Del("Authorization")
		req.Header.Del("Proxy-Authorization")
		req.Header.Del("Cookie")
		return nil
	}

	return &client
}

func downloadSingleAsset(
	ctx context.Context,
	client *http.Client,
	cfg Config,
	basePath string,
	kind graphiql.AssetKind,
	asset graphiql.Asset,
) (DownloadedAsset, error) {
	localPath := kind.LocalPath()
	sourceURL := asset.URL.String()
	destination, err := PublicPath(basePath, localPath)
	if err != nil {
		return DownloadedAsset{}, err
	}

	data, err := fetchWithRetries(ctx, client, cfg, localPath, sourceURL)
	if err != nil {
		return DownloadedAsset{}, err
	}

	var verified graphiql.SRIHash
	if !cfg.InsecureSkipDownloadIntegrity {
		if asset.Integrity.IsZero() {
			return DownloadedAsset{}, fmt.Errorf("%w: %s has no configured SRI hash", ErrMissingIntegrityHash, localPath)
		}
		if err := asset.Integrity.Verify(localPath, data); err != nil {
			return DownloadedAsset{}, err
		}
		verified = asset.Integrity
	}

	if err := writeAnchoredAtomically(basePath, localPath, data); err != nil {
		return DownloadedAsset{}, err
	}

	return DownloadedAsset{
		Kind:         kind,
		SourceURL:    SanitizeURLForDiagnostics(sourceURL),
		Destination:  destination,
		BytesWritten: len(data),
		VerifiedSRI:  verified,
	}, nil
}

func fetchWithRetries(
	ctx context.Context,
	client *http.Client,
	cfg Config,
	localPath string,
	sourceURL string,
) ([]byte, error) {
	backoff := cfg.effectiveRetryBackoff()
	timeout := cfg.effectiveDownloadTimeout()
	maxBytes := cfg.effectiveMaxDownloadBytes()
	safeURL := SanitizeURLForDiagnostics(sourceURL)
	totalAttempts := 1 + len(backoff)

	var lastErr error
	for attempt := range totalAttempts {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("%w: %s (%s): %w", ErrDownloadFailed, localPath, safeURL, err)
		}

		data, err := fetchOnce(ctx, client, cfg.AllowInsecureDownloadHTTP, timeout, maxBytes, localPath, sourceURL, safeURL)
		if err == nil {
			return data, nil
		}
		lastErr = err

		// Do not retry permanent policy, size, or parent-cancellation errors.
		if errors.Is(err, ErrDownloadTooLarge) ||
			errors.Is(err, ErrInsecureDownloadURL) ||
			errors.Is(err, ErrRedirectBlocked) ||
			ctx.Err() != nil {
			return nil, err
		}

		if attempt < len(backoff) {
			delay := backoff[attempt]
			if delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return nil, fmt.Errorf("%w: %s (%s): %w", ErrDownloadFailed, localPath, safeURL, ctx.Err())
				case <-timer.C:
				}
			}
		}
	}

	return nil, lastErr
}

func fetchOnce(
	ctx context.Context,
	client *http.Client,
	allowHTTP bool,
	timeout time.Duration,
	maxBytes int64,
	localPath string,
	sourceURL string,
	safeURL string,
) ([]byte, error) {
	attemptCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(attemptCtx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %s (%s): invalid HTTP request", ErrDownloadFailed, localPath, safeURL)
	}

	resp, err := client.Do(req)
	if resp != nil && resp.Body != nil {
		defer func() { _ = resp.Body.Close() }()
	}
	if err != nil {
		var policyErr *redirectPolicyError
		if errors.As(err, &policyErr) {
			return nil, fmt.Errorf("%w: %s (%s): %s", policyErr.sentinel, localPath, safeURL, policyErr.reason)
		}
		if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("%w: %s (%s): download attempt timed out after %s", ErrDownloadFailed, localPath, safeURL, timeout)
		}
		return nil, fmt.Errorf("%w: %s (%s): HTTP transport error", ErrDownloadFailed, localPath, safeURL)
	}

	if resp.Request != nil && resp.Request.URL != nil {
		finalScheme := strings.ToLower(resp.Request.URL.Scheme)
		finalAllowed := finalScheme == "https" || (allowHTTP && finalScheme == "http")
		if !finalAllowed {
			return nil, fmt.Errorf("%w: %s (%s)", ErrInsecureDownloadURL, localPath, SanitizeURLForDiagnostics(resp.Request.URL.String()))
		}
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %s (%s): HTTP status %d", ErrDownloadFailed, localPath, safeURL, resp.StatusCode)
	}

	if resp.ContentLength > maxBytes {
		return nil, fmt.Errorf("%w: %s exceeds %d bytes", ErrDownloadTooLarge, localPath, maxBytes)
	}

	limited := io.LimitReader(resp.Body, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		if errors.Is(attemptCtx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("%w: %s (%s): download attempt timed out after %s", ErrDownloadFailed, localPath, safeURL, timeout)
		}
		return nil, fmt.Errorf("%w: %s (%s): failed to read response body", ErrDownloadFailed, localPath, safeURL)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: %s exceeds %d bytes", ErrDownloadTooLarge, localPath, maxBytes)
	}

	return data, nil
}

// writeAnchoredAtomically writes data to <basePath>/public/<relativePath> by
// opening basePath once via os.OpenRoot, descending through public and every
// child directory with symlink-checked openChildDirNoFollow handles, creating
// an exclusive temporary file in the leaf directory, syncing it, and renaming
// it atomically after confirming the destination is not a symlink.
func writeAnchoredAtomically(basePath, relativePath string, data []byte) error {
	clean, err := graphiql.ValidateLocalAssetPath(relativePath)
	if err != nil {
		return err
	}
	baseRoot, err := os.OpenRoot(basePath)
	if err != nil {
		return fmt.Errorf("laravelgraphiql: open base directory: %w", err)
	}
	defer func() { _ = baseRoot.Close() }()

	current, err := openChildDirNoFollow(baseRoot, "public", true)
	if err != nil {
		return fmt.Errorf("laravelgraphiql: open public directory: %w", err)
	}
	defer func() { _ = current.Close() }()

	segments := strings.Split(clean, "/")
	fileName := segments[len(segments)-1]
	for _, seg := range segments[:len(segments)-1] {
		next, err := openChildDirNoFollow(current, seg, true)
		if err != nil {
			return fmt.Errorf("laravelgraphiql: open directory %q: %w", seg, err)
		}
		_ = current.Close()
		current = next
	}

	if err := ensureRegularOrAbsent(current, fileName); err != nil {
		return err
	}

	tempName, tempFile, err := createExclusiveTempFile(current, fileName)
	if err != nil {
		return err
	}

	writeErr := writeAndSync(tempFile, data)
	closeErr := tempFile.Close()
	if writeErr != nil {
		_ = current.Remove(tempName)
		return fmt.Errorf("laravelgraphiql: write temporary asset %q: %w", fileName, writeErr)
	}
	if closeErr != nil {
		_ = current.Remove(tempName)
		return fmt.Errorf("laravelgraphiql: close temporary asset %q: %w", fileName, closeErr)
	}

	if err := ensureRegularOrAbsent(current, fileName); err != nil {
		_ = current.Remove(tempName)
		return err
	}
	if err := current.Rename(tempName, fileName); err != nil {
		_ = current.Remove(tempName)
		return fmt.Errorf("laravelgraphiql: rename asset %q: %w", fileName, err)
	}
	return nil
}

func ensureRegularOrAbsent(dir *os.Root, fileName string) error {
	info, err := dir.Lstat(fileName)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: refusing to overwrite symlink or non-regular file %q", ErrSymlinkViolation, fileName)
	}
	return nil
}

func createExclusiveTempFile(dir *os.Root, fileName string) (string, *os.File, error) {
	var randBytes [8]byte
	for range maxTempAttempts {
		if _, err := rand.Read(randBytes[:]); err != nil {
			return "", nil, fmt.Errorf("laravelgraphiql: generate temporary file name: %w", err)
		}
		candidate := "." + fileName + ".tmp." + hex.EncodeToString(randBytes[:])
		f, err := dir.OpenFile(candidate, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", nil, fmt.Errorf("laravelgraphiql: create temporary asset %q: %w", candidate, err)
		}
		return candidate, f, nil
	}
	return "", nil, fmt.Errorf("laravelgraphiql: could not allocate unique temporary file for %q", fileName)
}

func writeAndSync(f *os.File, data []byte) error {
	for len(data) > 0 {
		n, err := f.Write(data)
		if err != nil {
			return err
		}
		data = data[n:]
	}
	return f.Sync()
}

// DownloadAssetsCommand implements the "graphiql:download-assets" Laravel
// console command.
//
// PHP equivalent: MLL\GraphiQL\DownloadAssetsCommand.
type DownloadAssetsCommand struct {
	cfg      Config
	basePath string
}

// Name returns the console command name ("graphiql:download-assets").
func (*DownloadAssetsCommand) Name() string { return "graphiql:download-assets" }

// Description returns the console command description matching upstream PHP.
func (*DownloadAssetsCommand) Description() string {
	return "Download the newest version of the GraphiQL assets to serve them locally."
}

// Run downloads all seven GraphiQL assets to public/vendor/graphiql/ with
// integrity verification and reports each written file to c.
func (cmd *DownloadAssetsCommand) Run(ctx context.Context, c *console.Console) error {
	report, err := DownloadAssets(ctx, cmd.cfg, cmd.basePath)
	if err != nil {
		return err
	}
	for _, f := range report.Files {
		c.Success(fmt.Sprintf("Downloaded %s (%d bytes)", f.Kind.LocalPath(), f.BytesWritten))
	}
	return nil
}
