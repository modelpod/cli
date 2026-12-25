# modelpod

[简体中文](README.zh-CN.md)

The command-line client for [ModelPod](https://www.modelpod.ai) — an all-in-one multimodal AI creative studio for photoreal images, native transparent RGBA assets, 4K video, 480p Draft-to-1080p renders, multilingual voiceovers, and talking avatars backed by persistent **Assets**, **Characters**, and **Brand Kits**.

```bash
modelpod auth login
modelpod image "minimalist matte black espresso icon" --transparent -o ./out
```

Every command works for humans (clean tables, progress on stderr) and for scripts or AI agents: pass `--json` for a single JSON document on stdout, and branch on semantic [exit codes](#exit-codes).

For chat assistants that support MCP directly (Claude, ChatGPT, Cursor, Codex, Grok, OpenClaw), see [`modelpod/agent-plugins`](https://github.com/modelpod/agent-plugins) and [ModelPod Connect](https://www.modelpod.ai/connect). This CLI is built for terminals, shell scripts, CI pipelines, and shell-only agents.

## Install

All channels ship the exact same static Go binary.

```bash
brew install --cask modelpod/tap/modelpod
```

```bash
npm install -g modelpod
```

```bash
pipx install modelpod-cli
```

Or install from source (Go 1.24+):

```bash
go install github.com/modelpod/cli/cmd/modelpod@latest
```

Or download a signed archive from [GitHub Releases](https://github.com/modelpod/cli/releases).

Shell completion: `modelpod completion bash|zsh|fish|powershell` (installed automatically by Homebrew).

## Sign in

```bash
modelpod auth login
```

This registers an ephemeral PKCE (S256) public client via RFC 7591 DCR, opens your browser to authorize **ModelPod CLI**, and saves tokens in the system keychain (macOS Keychain, Windows Credential Manager, or Linux Secret Service; falls back to `0600` `credentials.json` on headless hosts).

To use a personal API key (`mp_key_...`) instead, create one at [ModelPod Console → API Keys](https://www.modelpod.ai/app?tab=billing&section=api-keys#api-keys):

```bash
export MODELPOD_API_KEY="mp_key_..."  # for scripts and CI (takes precedence)
modelpod auth login --with-api-key    # reads from stdin or hidden prompt
```

There is deliberately no `--api-key` flag so secrets never appear in shell history or process listings.

```bash
modelpod auth status   # active credential (masked)
modelpod auth logout   # revokes tokens on server and removes local credentials
```

## Examples

```bash
# Browse the public Studio model catalog (no login required)
modelpod models list --category video
modelpod models show kling-4.5-preview

# Estimate credits before running an expensive job
modelpod cost --tool create_video --tier draft --duration 5
modelpod balance

# Generate a native transparent RGBA PNG icon and download it
modelpod image "isometric matte espresso cup icon" --transparent -o ./out

# Edit a previously generated asset by asset_id
modelpod edit "replace background with sunlit marble countertop" --asset-id ast_123 -o ./out

# 480p Draft-first video workflow -> upgrade to 1080p
job=$(modelpod video "slow motion coffee pour" --tier draft --duration 5 --no-wait --json | jq -r .job_id)
modelpod job wait "$job" -o ./out
modelpod video promote "$job" --resolution 1080p --max-credits 300 -o ./out

# Multilingual voiceover (TTS) and subtitle transcription (STT)
modelpod voiceover "Welcome to ModelPod Creative Studio." --voice nova --format mp3 -o ./out
modelpod voiceover --mode stt --audio-asset-id ast_audio_1

# Async Studio Audio (Seed Audio 1.5): t2a, v2a, 30-lang dubbing, 3-stem separation
modelpod audio 'Narrator: "Welcome back." Soft rain outside.' --capability t2a -o ./out
modelpod audio --capability dubbing --video-asset-id ast_vid_1 --target-language ja --yes -o ./out
modelpod audio --capability separation --audio-asset-id ast_audio_1 -o ./out

# Lip-synced UGC talking avatar using a saved Character
modelpod avatar --character chr_presenter_1 --script "Here is how we cut video iteration cost by 60%." --yes -o ./out

# Persistent creative memory layer
modelpod brand-kit save --name "Acme" --color primary=#191918 --color accent=#D97706 --default
modelpod characters save --name "Milo" --description "Friendly barista mascot" --voice nova
modelpod assets search "coffee" --type image
```

## Commands

| Command | Purpose |
| --- | --- |
| `auth login [--with-api-key]` / `status` / `logout` | OAuth 2.1 PKCE+DCR browser sign-in or API key storage |
| `models list [--category]` / `models show <id>` | Browse the public Studio catalog (no sign-in required) |
| `capabilities [--category]` | Live authenticated MCP capabilities, rates, and plan summary |
| `cost --tool <tool> [-m] [--tier] [--duration] [--resolution] [-n]` | Exact credits & USD estimate plus affordability check |
| `balance [--open]` | Available credits & plan; `--open` launches billing console |
| `image <prompt> [-m] [--aspect] [-n] [--transparent] [--brand-kit] [--character]` | Generate photoreal images or transparent RGBA PNGs |
| `edit <prompt> [--asset-id \| --image] [-m] [--layer-decomposition]` | Edit saved assets or URLs; split layers |
| `video <prompt> [-m] [--tier] [--duration] [--resolution] [--asset-id] [--character]` | Generate video (T2V / I2V / R2V / 480p draft) |
| `video promote <draft-job-id> [--resolution 1080p]` | Upgrade approved 480p draft to final 1080p |
| `voiceover [text] [--mode tts\|stt] [--voice] [--character] [--format]` | Synthesize TTS voiceover or transcribe STT subtitles |
| `audio [prompt] [--capability t2a\|v2a\|dubbing\|separation] [-m] [--video-asset-id] [--audio-asset-id] [--target-language]` | Async Studio audio: voiced scenes, video scoring, 30-lang dubbing & stem separation |
| `avatar [--character \| --portrait-asset-id \| --portrait-url] [--script \| --audio-asset-id]` | Create lip-synced talking-avatar videos |
| `job get <id>` / `job wait <id> [-o dir] [--timeout]` | Inspect or poll async jobs and download outputs |
| `assets search [query] [--type] [--tag] [--since]` | Recall saved images, videos, and audio across sessions |
| `characters list` / `characters save --name ...` | Manage persistent Characters and SKU product cards |
| `brand-kit get [id]` / `brand-kit save --name ...` | Manage persistent Brand Kits |
| `config list` / `get` / `set` | Local preferences (`config.toml`) |
| `version`, `completion` | Version info and shell completions |

Global flags: `--json`, `--quiet`, `--no-color`, `--debug`, `--no-wait`, `-o/--output <dir>`, `--force`, `--max-credits <n>`, `--max-cost <usd>`, `--yes`, `--timeout <duration>`.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | General error (including failed generation job) |
| 2 | Usage error |
| 3 | Authentication required or rejected |
| 4 | Rate limited |
| 5 | Not found |
| 6 | Billing: insufficient credits, over `--max-credits`/`--max-cost`, or spend unconfirmed |
| 7 | Timeout |
| 8 | Validation error |

## Spending guard & security

- **Credits-first spending guard**: Before every paid generation, the CLI calls `estimate_credits`:
  - At or below `spend.confirm_above_credits` (default `100` credits = `$1.00`): proceeds automatically.
  - Above threshold in an interactive terminal: prompts `[y/N]`.
  - Above threshold in a non-interactive terminal (scripts / CI / agents): **refuses with exit code 6** unless `--yes`, `--max-credits <n>`, or `--max-cost <usd>` is provided.
  - `--max-credits` / `--max-cost` is always a hard cap (`--yes` never overrides it).
- **Host-bound credentials**: Credentials are stored per normalized origin (`https://app.modelpod.ai`), HTTP redirects are disabled on authenticated calls, and plain `http://` is rejected except for loopback (`127.0.0.1`, `::1`, `localhost`).
- **Isolated downloads**: `-o` downloads use a separate credential-free HTTPS-only client, sniff MIME types for extensions, sanitize filenames, and refuse overwrites unless `--force` is set.
- **Sanitized terminal output**: ANSI/OSC escape sequences and Unicode bidi overrides are stripped before printing server strings.

## Environment variables & configuration

| Environment variable | Purpose |
| --- | --- |
| `MODELPOD_API_KEY` | Personal API key (`mp_key_...`); overrides stored credentials |
| `MODELPOD_BASE_URL` | API/MCP origin (default `https://app.modelpod.ai`) |
| `MODELPOD_WEB_URL` | Web console origin (default `https://www.modelpod.ai`) |
| `MODELPOD_CONFIG_DIR` | Override directory for `config.toml` and fallback `credentials.json` |
| `NO_COLOR` | Disable colors |

## Development

```bash
go test -race -count=1 ./...
go vet ./...
goreleaser check
goreleaser release --snapshot --clean --skip=sign,sbom
node scripts/build-npm.mjs
python3 scripts/build_wheels.py
```

## License

[MIT](LICENSE)
