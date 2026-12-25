# npm packaging

`scripts/build-npm.mjs` assembles seven packages from GoReleaser's `dist/`:

- `npm/dist/modelpod` — launcher package (`modelpod`) with no install scripts
- `npm/dist/cli-<os>-<cpu>` — platform binary packages (`@modelpod/cli-darwin-arm64`, `@modelpod/cli-darwin-x64`, `@modelpod/cli-linux-arm64`, `@modelpod/cli-linux-x64`, `@modelpod/cli-win32-arm64`, `@modelpod/cli-win32-x64`)

## Local build

```bash
goreleaser release --snapshot --clean --skip=sign,sbom
node scripts/build-npm.mjs
```
