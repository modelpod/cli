# modelpod CLI

[English](README.md)

[ModelPod](https://www.modelpod.ai) 官方命令行工具 — 在终端、脚本、CI 或纯 Shell Agent 中直接调用 ModelPod 全部 14 个多模态创意工作室能力：写实生图、原生透明 RGBA 素材、图片编辑与图层拆分、4K 视频、480p Draft-to-1080p 升级、多语言 TTS/STT 配音、口播数字人，以及跨会话持久化的 **Assets**、**Characters** 和 **Brand Kits**。

```bash
modelpod auth login
modelpod image "minimalist matte black espresso icon" --transparent -o ./out
```

所有命令均同时面向人类（对齐表格、stderr 进度）与程序/Agent：附加 `--json` 在 stdout 输出单份 JSON 文档，并通过语义化退出码（`0..8`）分支处理。

## 安装

所有渠道均分发同一份零依赖静态 Go 二进制：

```bash
brew install --cask modelpod/tap/modelpod
```

```bash
npm install -g modelpod
```

```bash
pipx install modelpod-cli
```

或使用 Go 安装（Go 1.24+）：

```bash
go install github.com/modelpod/cli/cmd/modelpod@latest
```

## 登录认证

```bash
modelpod auth login
```

默认走 OAuth 2.1 PKCE (S256) + RFC 7591 动态注册（`127.0.0.1` 随机端口回调），令牌存入系统钥匙串（无钥匙串环境自动降级为 `0600` 权限的 `credentials.json`）。

也支持个人 API Key（在 [ModelPod 控制台 API Keys](https://www.modelpod.ai/app?tab=billing&section=api-keys#api-keys) 创建 `mp_key_...`）：

```bash
export MODELPOD_API_KEY="mp_key_..."  # 适合脚本与 CI，优先级最高
modelpod auth login --with-api-key    # 从 stdin 或隐藏输入读取并存入钥匙串
```

## 常用示例

```bash
# 免登录浏览公开 Studio 模型目录
modelpod models list --category video
modelpod models show kling-4.5-preview

# 估价与查看积分余额
modelpod cost --tool create_video --tier draft --duration 5
modelpod balance

# 生成原生透明 RGBA PNG 并下载到 ./out
modelpod image "isometric matte espresso cup icon" --transparent -o ./out

# 480p 草稿验证动效 -> 一键升级 1080p 成片
job=$(modelpod video "slow motion coffee pour" --tier draft --duration 5 --no-wait --json | jq -r .job_id)
modelpod job wait "$job" -o ./out
modelpod video promote "$job" --resolution 1080p --max-credits 300 -o ./out

# 多语言配音（TTS）与字幕转写（STT）
modelpod voiceover "欢迎来到 ModelPod 创意工作室。" --voice nova --format mp3 -o ./out
modelpod voiceover --mode stt --audio-asset-id ast_audio_1

# 异步音频创作（Seed Audio 1.5：文生音频 / 视频配乐 / 30 语种视频译配 / 三轨分离）
modelpod audio '旁白：“欢迎来到新品发布现场。” 伴随柔和雨声环境音。' --capability t2a -o ./out
modelpod audio --capability dubbing --video-asset-id ast_vid_1 --target-language en --yes -o ./out
modelpod audio --capability separation --audio-asset-id ast_audio_1 -o ./out

# 口播数字人视频
modelpod avatar --character chr_presenter_1 --script "3 分钟做出一条高转化电商口播广告。" --yes -o ./out

# 持久化创意记忆层
modelpod brand-kit save --name "Acme" --color primary=#191918 --default
modelpod characters save --name "Milo" --voice nova
modelpod assets search "coffee" --type image
```

## 消费守卫（Spending Guard）

每次付费生成前都会自动调用 `estimate_credits`：
- 预估积分 ≤ `spend.confirm_above_credits`（默认 `100` 积分 = `$1.00`）：直接执行。
- 超出阈值且在交互终端：提示 `[y/N]` 确认。
- 超出阈值且在非交互环境（脚本 / CI / Agent）：**默认拒绝并以退出码 `6` 退出**，除非显式传入 `--yes`、`--max-credits <n>` 或 `--max-cost <usd>`。
- `--max-credits` / `--max-cost` 为硬上限，`--yes` 不会覆盖它。

## 许可证

[MIT](LICENSE)
