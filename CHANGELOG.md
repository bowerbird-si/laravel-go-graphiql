# Changelog

All notable changes to this package. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow the package standards'
versioning rules: while the version is `0.x`, a minor release may break, a patch never does.

## [Unreleased]

## [0.4.0] - 2026-12-30

### Added

- Set GRAPHIQL_ASSET_URL to give GraphiQL its own local asset base. Use a single slash for the page origin. When blank or omitted, the previous ASSET_URL fallback still applies.

### Changed

- **Breaking:** The Version constant now matches the module release.

### Migration from 0.3

Keep your existing ASSET_URL to share the Vite host. Set GRAPHIQL_ASSET_URL only if your GraphiQL files live elsewhere. Update exact checks of graphiql.Version from "0.1.0" to "0.4.0".

## [0.3.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.4.0).

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-graphiql v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-graphiql@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-graphiql v0.3.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).
- Implemented `auth.Users.FindByEmail` on test user stores for Laravel for Go v0.4.0.

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-graphiql v0.1.1
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-graphiql@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-graphiql v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.1] - 2026-12-13

### Tests

- Verify that the download client strips a seeded `Proxy-Authorization` header before following an allowlisted redirect.

### Documentation

- Recommend `RootRelativeLocalAssets: true` when `ASSET_URL` is unset behind untrusted proxies. The v0.1.x default is `false`.

## [0.1.0] - 2026-12-12

### Added

- Standard-library-only `graphiql` core package with validated URL (`EndpointURL`, `SubscriptionURL`, `AssetURL`), CSP nonce (`CSPNonce`), W3C SRI hash (`SRIHash`), language tag, header, and local path types, SHA-384-pinned GraphiQL 4 CDN asset metadata, and `html/template` page rendering (`RenderHTML`, `RenderPage`, `WritePage`).
- Laravel for Go 0.3 adapter (`laravelgraphiql`) with environment-gated route registration (`GRAPHIQL_ENABLED`, local-only by default), multiple route support (`URI`, `Prefix`, `Domain`, `Name`, `Group`, `Middleware`, `Headers`, `CSRF`), per-request `vite.CSPNonce` propagation, `Cache-Control: private, no-store` IDE responses, `vendor:publish graphiql` view overrides (`graphiql::index`), symlink-safe local asset resolution, and the `graphiql:download-assets` command with mandatory SRI preflight, HTTPS enforcement, redirect isolation, whole-attempt deadlines, per-file size caps, and atomic writes.
- Documentation site pages (`docs/`), parity contract (`parity.toml` with 16 covered and 8 diverged abilities), threat model (`design/threat-model.md`), conformance tests synced from `laravel-rust-graphiql`, and Go fuzz targets.
