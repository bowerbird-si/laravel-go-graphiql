// Provenance: ported from src/GraphiQLAsset.php in mll-lab/laravel-graphiql
// v4.2.0 (MIT), using os.Root + Lstat/SameFile traversal to block symlink
// escapes beneath public/.

package laravelgraphiql

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/urls"

	"github.com/bowerbird-si/laravel-go-graphiql"
)

// PublicPath resolves relativePath (for example "vendor/graphiql/graphiql.js")
// beneath <basePath>/public/, rejecting directory traversal, absolute paths,
// backslashes, and control bytes.
//
// PHP equivalent: GraphiQLAsset::publicPath($path).
func PublicPath(basePath, relativePath string) (string, error) {
	clean, err := graphiql.ValidateLocalAssetPath(relativePath)
	if err != nil {
		return "", err
	}
	return filepath.Join(basePath, "public", filepath.FromSlash(clean)), nil
}

// LocalURL builds the application URL for a local asset path using Laravel's
// request origin inside an HTTP request or APP_URL outside a request.
//
// PHP equivalent: GraphiQLAsset::localURL($path) when both asset URL settings are unset.
func LocalURL(ctx context.Context, relativePath string) (graphiql.AssetURL, error) {
	clean, err := graphiql.ValidateLocalAssetPath(relativePath)
	if err != nil {
		return graphiql.AssetURL{}, err
	}
	return graphiql.ParseAssetURL(urls.To(ctx, clean))
}

// LocalURLForConfig builds the application URL for a local asset path,
// honoring [Config.AssetURL] (GRAPHIQL_ASSET_URL or ASSET_URL) when set, [Config.RootRelativeLocalAssets]
// when enabled, and falling back to [LocalURL] otherwise.
//
// PHP equivalent: GraphiQLAsset::localURL($path) / UrlGenerator::asset().
func LocalURLForConfig(ctx context.Context, cfg Config, relativePath string) (graphiql.AssetURL, error) {
	clean, err := graphiql.ValidateLocalAssetPath(relativePath)
	if err != nil {
		return graphiql.AssetURL{}, err
	}
	if cfg.AssetURL != "" {
		return LocalURLWithOrigin(cfg.AssetURL, clean)
	}
	if cfg.RootRelativeLocalAssets {
		return graphiql.ParseAssetURL("/" + clean)
	}
	return LocalURL(ctx, clean)
}

func validateAssetBaseURL(raw string) error {
	if _, err := graphiql.ParseAssetURL(raw); err != nil {
		return err
	}
	if strings.ContainsAny(raw, "?#") {
		return &graphiql.ValidationError{
			Sentinel: graphiql.ErrInvalidAssetURL,
			Reason:   "asset base URL must not contain query parameters or a fragment",
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return &graphiql.ValidationError{
			Sentinel: graphiql.ErrInvalidAssetURL,
			Reason:   "asset base URL must be a valid URL without query, fragment, or userinfo",
		}
	}
	if parsed.User != nil {
		return &graphiql.ValidationError{
			Sentinel: graphiql.ErrInvalidAssetURL,
			Reason:   "asset base URL must not contain userinfo",
		}
	}
	if parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.RawFragment != "" {
		return &graphiql.ValidationError{
			Sentinel: graphiql.ErrInvalidAssetURL,
			Reason:   "asset base URL must not contain query parameters or a fragment",
		}
	}
	return nil
}

// LocalURLWithOrigin joins relativePath structurally onto origin (for example
// "https://api.example.com" or "https://assets.example.com/static") and
// validates the resulting [graphiql.AssetURL]. Origin must not contain
// userinfo, query parameters, or fragments.
func LocalURLWithOrigin(origin, relativePath string) (graphiql.AssetURL, error) {
	clean, err := graphiql.ValidateLocalAssetPath(relativePath)
	if err != nil {
		return graphiql.AssetURL{}, err
	}
	segments := strings.Split(clean, "/")
	escaped := make([]string, len(segments))
	for i, seg := range segments {
		escaped[i] = url.PathEscape(seg)
	}
	joinedPath := strings.Join(escaped, "/")
	if origin == "" {
		return graphiql.ParseAssetURL("/" + joinedPath)
	}
	if err := validateAssetBaseURL(origin); err != nil {
		return graphiql.AssetURL{}, err
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return graphiql.AssetURL{}, &graphiql.ValidationError{
			Sentinel: graphiql.ErrInvalidAssetURL,
			Reason:   "asset base URL must be a valid URL without query, fragment, or userinfo",
		}
	}
	basePath := strings.TrimRight(parsed.EscapedPath(), "/")
	parsed.Path = ""
	parsed.RawPath = ""
	if basePath == "" {
		parsed.RawPath = "/" + joinedPath
		parsed.Path = "/" + clean
	} else {
		parsed.RawPath = basePath + "/" + joinedPath
		parsed.Path = strings.TrimRight(parsed.Path, "/") + "/" + clean
		if rawUnescaped, err := url.PathUnescape(parsed.RawPath); err == nil {
			parsed.Path = rawUnescaped
		}
	}
	return graphiql.ParseAssetURL(parsed.String())
}

// AvailableAssets resolves all seven GraphiQL assets against
// <basePath>/public/, preferring local regular non-symlink files and falling
// back to configured CDN assets (with SRI hashes) otherwise.
//
// PHP equivalent: GraphiQLAsset::availableURL($local, $sourceURL) across all
// seven accessors.
func AvailableAssets(ctx context.Context, configured graphiql.Assets, basePath string) (graphiql.Assets, error) {
	return configured.ResolveLocal(
		func(localPath string) bool { return localAssetFileExists(basePath, localPath) },
		func(localPath string) (graphiql.AssetURL, error) { return LocalURL(ctx, localPath) },
	)
}

// AvailableAssetsForConfig resolves all seven GraphiQL assets against
// <basePath>/public/, honoring [Config.AssetURL] and
// [Config.RootRelativeLocalAssets].
func AvailableAssetsForConfig(ctx context.Context, configured graphiql.Assets, cfg Config, basePath string) (graphiql.Assets, error) {
	return configured.ResolveLocal(
		func(localPath string) bool { return localAssetFileExists(basePath, localPath) },
		func(localPath string) (graphiql.AssetURL, error) { return LocalURLForConfig(ctx, cfg, localPath) },
	)
}

// AvailableAssetsWithOrigin resolves all seven GraphiQL assets against
// <basePath>/public/ using origin instead of reading a Laravel request context.
func AvailableAssetsWithOrigin(configured graphiql.Assets, basePath, origin string) (graphiql.Assets, error) {
	return configured.ResolveLocal(
		func(localPath string) bool { return localAssetFileExists(basePath, localPath) },
		func(localPath string) (graphiql.AssetURL, error) { return LocalURLWithOrigin(origin, localPath) },
	)
}

// openChildDirNoFollow descends one path segment from parent without following
// symlinks. It verifies the opened directory handle matches the Lstat metadata
// via os.SameFile so a concurrent symlink swap cannot divert traversal.
func openChildDirNoFollow(parent *os.Root, segment string, createIfMissing bool) (*os.Root, error) {
	info, err := parent.Lstat(segment)
	if errors.Is(err, os.ErrNotExist) && createIfMissing {
		if mkErr := parent.Mkdir(segment, 0o755); mkErr != nil && !errors.Is(mkErr, os.ErrExist) {
			return nil, mkErr
		}
		info, err = parent.Lstat(segment)
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, fmt.Errorf("%w: %q is not a regular directory", ErrSymlinkViolation, segment)
	}
	child, err := parent.OpenRoot(segment)
	if err != nil {
		return nil, err
	}
	openedInfo, err := child.Stat(".")
	if err != nil {
		_ = child.Close()
		return nil, err
	}
	if !os.SameFile(info, openedInfo) {
		_ = child.Close()
		return nil, fmt.Errorf("%w: directory %q changed during open", ErrSymlinkViolation, segment)
	}
	return child, nil
}

// localAssetFileExists reports whether relativePath exists as a regular,
// non-symlink file strictly beneath <basePath>/public without following
// symlinks in any directory segment or the final file entry.
func localAssetFileExists(basePath, relativePath string) bool {
	if basePath == "" {
		return false
	}
	clean, err := graphiql.ValidateLocalAssetPath(relativePath)
	if err != nil {
		return false
	}
	baseRoot, err := os.OpenRoot(basePath)
	if err != nil {
		return false
	}
	defer func() { _ = baseRoot.Close() }()

	current, err := openChildDirNoFollow(baseRoot, "public", false)
	if err != nil {
		return false
	}
	defer func() { _ = current.Close() }()

	segments := strings.Split(clean, "/")
	fileName := segments[len(segments)-1]
	for _, seg := range segments[:len(segments)-1] {
		next, err := openChildDirNoFollow(current, seg, false)
		if err != nil {
			return false
		}
		_ = current.Close()
		current = next
	}

	info, err := current.Lstat(fileName)
	if err != nil {
		return false
	}
	return info.Mode().IsRegular()
}
