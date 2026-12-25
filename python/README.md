# Python wheel packaging

`scripts/build_wheels.py` builds six platform-specific wheels (`modelpod-cli`) from GoReleaser's `dist/` using Python's standard library only. Each wheel bundles the static `modelpod` Go binary under `modelpod_cli-<version>.data/scripts/`.

## Local build

```bash
goreleaser release --snapshot --clean --skip=sign,sbom
python3 scripts/build_wheels.py
```
