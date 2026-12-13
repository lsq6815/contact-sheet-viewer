# Contact Sheet Viewer

[![CI](https://github.com/lsq6815/contact-sheet-viewer/actions/workflows/ci.yml/badge.svg)](https://github.com/lsq6815/contact-sheet-viewer/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

按 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 实现的 v1.0.0（M0–M3）工程基线。

当前已实现 M0–M3 链路：

- Go 本地服务：`/healthz`、`/v1/capabilities`、`/v1/session`
- 本地媒体 Source 注册、ffprobe 探测、路径白名单、LRU 注册表
- 打开方式：本地路径、系统文件选择器（上传到缓存）、页面拖拽（上传到缓存）
- 原始媒体直放（`GET /v1/sources/{id}/stream`，支持 Range/ETag）
- contact sheet 采样：uniform / interval / scene / keyframe 四种策略，FFmpeg 抽帧、Go 侧 JPEG 拼图、内容寻址缓存
- 异步拼图任务：未命中缓存返回 `202 + Job`，命中返回 `200 + Sheet`；任务进度、SSE、取消
- 播放兜底：remux（`-c copy + faststart`）与 HLS fMP4 转码会话，硬件编码器探测与 `libx264` 回退
- 能力协商：前端按 RFC 6381 上报容器/编解码能力，后端决定 `direct`/`remux`/`hls`/`native_image`/`unsupported`
- 动图：GIF/APNG/WebP 以 `<img>` 原生循环播放
- React 播放器与拼图网格：拖拽/选择文件/输入路径打开、播放、12 格首屏、当前格高亮、点击 seek、转码/HLS 播放、任务进度与取消
- 审片交互：12/24/48/96 密度预设与列数调整、DPR 感知 tileWidth、悬停放大预览、逐帧与 §8.6 快捷键、单页 JPEG / 多页 zip 导出
- HDR/alpha：probe 标记、HDR HLS tonemap 能力探测与无能力时的降级提示、alpha 转码丢失提示
- CLI：`csviewer probe`、`csviewer sheet`、`csviewer cache clear`，复用 Go core 且不启动 HTTP
- Tauri 桌面壳：打包 `csviewer` sidecar，主窗口加载本地服务 UI，原生文件对话框，单实例，Windows NSIS 安装包
- OpenAPI 3.1 契约，生成 Go strict server 与 TypeScript React Query 客户端
- 配置优先级、结构化日志、请求 ID、优雅关闭、Host/Origin 校验、Cookie 会话、CSRF、安全响应头
- Go 单测、Vitest、Playwright 端到端、golangci-lint、ESLint、Prettier、TypeScript 检查
- 单二进制构建，前端产物通过 `go:embed` 打入

Tauri 自动更新、Docker 与可选服务端模式留待后续。

## 技术栈

| 层 | 选择 | 当前版本 |
| --- | --- | --- |
| 后端 | Go + chi + oapi-codegen | Go 1.27.5 / chi 5.5.0 |
| 契约 | OpenAPI 3.1 | — |
| 前端 | React + TypeScript + Vite | React 19.3 / TS 5.9 / Vite 8.4 |
| 状态 | TanStack Query + Zustand | 5.x |
| 样式 | Tailwind CSS | 4.3 |
| 生成客户端 | Orval | 8.52 |
| 测试 | Go testing / Vitest / Playwright | Vitest 5.1 / Playwright 1.66 |
| 任务运行 | Task | 3.55 |
| 媒体工具 | FFmpeg / ffprobe（外置） | 自动发现，示例环境 9.1 |

## 目录

```text
.
├── api/openapi.yaml          # 契约唯一来源
├── api/oapi-codegen.yaml     # Go 代码生成配置
├── cmd/csviewer/             # 进程入口（serve / probe / sheet / cache / version）
├── cmd/bumpversion/          # 版本升级工具
├── internal/
│   ├── api/                  # 路由、中间件、strict handler、生成的 Go 代码
│   ├── cache/                # 内容寻址拼图与 remux 媒体缓存
│   ├── cli/                  # probe / sheet / cache clear 子命令
│   ├── config/               # flag > env > TOML > 默认值
│   ├── jobs/                 # 任务队列、worker、进度、取消与事件订阅
│   ├── media/                # ffprobe 调用、探测模型与播放建议
│   ├── platform/             # FFmpeg 发现、编码器探测、打开浏览器
│   ├── playback/             # 播放决策、remux、HLS 会话与清理
│   ├── session/              # 内存会话与 CSRF
│   ├── sheet/                # uniform 采样、抽帧、JPEG 拼图与分页
│   ├── sources/              # 路径校验、指纹、LRU Source 注册表
│   ├── uploads/              # 浏览器上传流式落盘与清理
│   ├── version/              # semver、版本文件与 CHANGELOG 同步、Git 发布
│   └── webui/                # go:embed 前端产物与 SPA fallback
├── desktop/                  # Tauri v2 桌面壳（sidecar、原生对话框、单实例）
├── web/                      # React 应用、Orval 配置、Playwright
├── scripts/smoke.sh          # 启动二进制并校验 HTTP/UI
├── Taskfile.yml
├── VERSION                   # 权威版本号
├── CHANGELOG.md              # 版本变更记录（bump-version 自动维护）
└── docs/ARCHITECTURE.md
```

## 前置条件

- Windows / macOS / Linux
- [Scoop](https://scoop.sh/)（Windows 推荐）
- Git
- FFmpeg 与 ffprobe（探测与拼图需要；缺失时服务仍可启动，相关端点返回 `ffmpeg_unavailable`）
- 网络可访问 Go module proxy、npm registry、Playwright 下载源
- 桌面壳额外需要 Rust（MSVC 工具链）、Microsoft C++ Build Tools 与 WebView2 Runtime

### 安装工具链（Windows）

```powershell
scoop install go task golangci-lint pnpm
scoop install rustup
winget install --id Microsoft.VisualStudio.2022.BuildTools --exact `
  --override "--quiet --wait --add Microsoft.VisualStudio.Workload.VCTools --includeRecommended"
```

Node.js 26 与 npm 已在本机可用；pnpm 由 Scoop 安装。macOS/Linux 可用对应包管理器安装同版本工具。

### 安装依赖

```bash
pnpm -C web install
pnpm -C web exec playwright install chromium
```

## 快速开始

开发模式（两个进程，Vite 代理 `/v1` 到 8787）：

```bash
task dev
```

- 前端：http://localhost:5173
- 后端：http://127.0.0.1:8787

生产模式（单二进制 + 内嵌 UI）：

```bash
task build
./dist/csviewer serve --open
```

Windows：

```powershell
task build
.\dist\csviewer.exe serve --open
```

默认监听 `127.0.0.1:8787`，仅本机可访问。

## CLI

CLI 直接复用 Go core，不启动 HTTP 服务：

```bash
# 输出可读摘要；--json 输出机器可读结果
./dist/csviewer probe clip.mp4
./dist/csviewer probe clip.mp4 --json

# 生成 contact sheet；多页时自动追加 -1.jpg、-2.jpg
./dist/csviewer sheet clip.mp4 --out sheet.jpg --count 24 --cols 6 --tile-width 192
./dist/csviewer sheet clip.mp4 --out sheet.jpg --strategy interval --interval 5

# 清理生成的缓存（拼图、remux、HLS、上传副本与临时目录）
./dist/csviewer cache clear
```

`sheet` 支持 `--count`、`--cols`、`--tile-width`、`--gap`、`--quality`、`--strategy`、`--interval`、`--scene-threshold`、`--cache-dir` 与 `--extract-workers`。FFmpeg/ffprobe 按 `--ffmpeg`/`--ffprobe`、环境变量与 `PATH` 顺序发现。

## 桌面壳（Windows）

桌面壳位于 `desktop/`，使用 Tauri v2。它把 `csviewer` 作为 sidecar 打包，启动时以 `serve --port 0 --open=false` 运行，读取 stdout 握手 JSON，并让主窗口加载 `http://127.0.0.1:<port>/`。因此桌面版与 Web 版共用同一套 Cookie、CSRF、Range 与 HLS 链路。

```bash
task desktop:install   # 安装 @tauri-apps/cli
task desktop:dev       # 开发模式，自动构建并复制 sidecar
task desktop:build     # 产出 exe 与 NSIS 安装包
task desktop:test      # Rust 单元测试（含 sidecar 握手解析）
task desktop:selftest  # 运行打包后的 exe --selftest
task desktop:ci        # 测试 + 构建 + 自检
```

桌面任务通过 `scripts/with-rust.sh` 自动查找 `cargo`：优先使用 PATH，其次 `CARGO_HOME/bin`、Scoop rustup 和 `~/.cargo/bin`。如果仍未找到，先执行 `scoop install rustup` 并重开终端。

产物：

- 可执行文件：`desktop/src-tauri/target/release/csviewer-desktop.exe`
- 安装包：`desktop/src-tauri/target/release/bundle/nsis/`
- sidecar 暂存：`desktop/src-tauri/binaries/csviewer-<target-triple>.exe`（构建生成，不提交）

桌面模式通过原生文件对话框选择媒体，并把路径交给 `POST /v1/sources`；浏览器模式仍是文件上传/路径输入。第二次启动会聚焦已有窗口，不会启动第二个 sidecar。`--selftest` 会启动 sidecar、校验握手、`/healthz` 与内嵌 UI 后退出。桌面模式只额外放开 Tauri IPC 所需的 `connect-src`，其余安全默认值不变。

## Task 命令

| 命令 | 说明 |
| --- | --- |
| `task dev` | 并行启动 Go 后端与 Vite |
| `task gen` | 从 OpenAPI 生成 Go strict server 与 TS 客户端 |
| `task bump-version -- auto` | 按 Conventional Commits 推导版本，并完成升级、写入 CHANGELOG、生成客户端、commit、tag |
| `task bump-version -- patch` | 显式升级 `patch`/`minor`/`major` 或指定 `X.Y.Z` |
| `task version:check` | 校验 `VERSION`、Taskfile、package.json、OpenAPI 与 CHANGELOG 的版本一致（lint 已包含） |
| `task fmt` | gofmt + Prettier |
| `task lint` | gofmt 检查、go vet、golangci-lint、ESLint、Prettier、tsc |
| `task test` | Go 单测 + Vitest |
| `task build` | 构建前端、同步 embed 目录、编译 `dist/csviewer(.exe)` |
| `task smoke` | 启动二进制，校验 health、session、capabilities、内嵌 UI 后退出 |
| `task e2e` | Playwright 打开本地 MP4，断言 12 格拼图、播放与点击 seek |
| `task desktop:install` | 安装 Tauri CLI |
| `task desktop:sidecar` | 构建并暂存 sidecar |
| `task desktop:dev` | 启动 Tauri 开发窗口 |
| `task desktop:build` | 构建桌面 exe 与 NSIS 安装包 |
| `task desktop:test` | Rust 单元测试（含 sidecar 握手解析） |
| `task desktop:selftest` | 运行打包 exe 的 sidecar 自检 |
| `task desktop:ci` | 桌面测试 + 构建 + 自检 |
| `task ci` | 依次执行 gen、lint、test、build、smoke、e2e |

## 版本管理

根目录 `VERSION` 是权威版本源。发布新版本：

```bash
task bump-version -- patch    # 也可用 minor / major / 1.2.3
task bump-version -- auto     # 根据 Conventional Commits 自动选择
```

`auto` 的推导规则：

| 提交 | 版本变化 |
| --- | --- |
| `feat:` | minor |
| `fix:` / `perf:` | patch |
| `!`，如 `feat!:` | major |
| `BREAKING CHANGE:` / `BREAKING-CHANGE:` footer | major |
| `chore:` / `docs:` / `refactor:` / `test:` / `style:` / `build:` / `ci:` | 不升级 |

多个提交取最高级别；没有触发升级的提交时会报错。扫描范围从最近一个 `v*` tag 到 `HEAD`，没有 tag 时从最后一次修改 `VERSION` 的提交开始。breaking change 按标准 SemVer 升 major，例如 `0.1.0` -> `1.0.0`。

该命令会：

1. 同步 `VERSION`、`Taskfile.yml`、`web/package.json`、`api/openapi.yaml`。
2. 把最近一个 `v*` tag 之后的 Conventional Commits 写入 `CHANGELOG.md` 的新版本小节。
3. 运行 `task gen`，更新生成的 Go 与 TypeScript 客户端。
4. 创建 `chore: bump version to X.Y.Z` 提交和注解 tag `vX.Y.Z`。

`CHANGELOG.md` 采用 [Keep a Changelog](https://keepachangelog.com/) 格式，新小节按提交类型分组：`feat` → Added，`fix` → Fixed，`perf`/`refactor`/`revert` → Changed，`security` → Security，breaking change 会标记为 `**BREAKING**`；`chore`、`docs`、`test`、`style`、`build`、`ci` 与无法识别的提交不写入。`task version:check` 会校验最新发布小节与 `VERSION` 一致；文件不存在时跳过，便于补发旧 tag。

执行前要求工作树干净，并且已配置 `git user.name` / `user.email`。命令不会 push 远程，需要时再执行 `git push --follow-tags`。

Task 会先解析自己的参数，传给 bump 工具的 flag 必须放在 `--` 之后，例如 `task bump-version -- patch --dry-run`。

- `task bump-version -- patch --dry-run`：只展示将修改的文件和目标版本。
- `task bump-version -- auto --dry-run`：展示自动推导结果、扫描范围和将修改的文件。
- `task bump-version -- patch --no-git`：只更新文件并生成代码，不提交、不打 tag。
- `task version:check`：只校验版本一致性；`task lint` 与 CI 会自动执行。

## GitHub Release

推送 `v*` tag 会触发 `.github/workflows/release.yml`。工作流会：

1. 校验 tag 与 `VERSION` 一致。
2. 在 Linux runner 上运行完整 `task ci`。
3. 交叉编译 Linux/macOS/Windows × amd64/arm64 的 CLI 压缩包。
4. 若 tag 包含桌面壳（`desktop/src-tauri`），在 Windows runner 构建 NSIS 安装包。
5. 生成 `SHA256SUMS`，创建或更新对应 tag 的 GitHub Release。

补发已有 tag 的 release：

```bash
gh workflow run release.yml -f tag=v1.0.0
```

旧 tag 若因 runner 环境差异无法通过完整 E2E，可追加 `-f run_tests=false` 只构建产物；新 tag 推送始终运行完整 `task ci`。

`v0.2.0` 早于桌面壳，补发时只会包含 CLI 包。

## 配置

优先级：CLI flag > 环境变量 > TOML > 默认值。

| Flag | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `--host` | `CSVIEWER_HOST` | `127.0.0.1` | 监听地址 |
| `--port` | `CSVIEWER_PORT` | `8787` | `0` 自动选择空闲端口 |
| `--open` | `CSVIEWER_OPEN` | `false` | 启动后打开浏览器 |
| `--cache-dir` | `CSVIEWER_CACHE_DIR` | 系统缓存目录 | 缓存根目录 |
| `--log-level` | `CSVIEWER_LOG_LEVEL` | `info` | `debug/info/warn/error` |
| `--ffmpeg` | `FFMPEG_PATH` | 自动发现 | ffmpeg 路径 |
| `--ffprobe` | `FFPROBE_PATH` | 自动发现 | ffprobe 路径 |
| `--token` | `CSVIEWER_TOKEN` | 随机生成 | 非浏览器客户端 Bearer token |
| `--allow-root` | `CSVIEWER_ALLOW_ROOTS` | 用户主目录 | 允许打开的媒体根目录，可重复；环境变量用路径分隔符分隔 |
| `--max-tiles` | `CSVIEWER_MAX_TILES` | `500` | 单张拼图最大格数 |
| `--extract-workers` | `CSVIEWER_EXTRACT_WORKERS` | `4` | 并行抽帧进程数 |
| `--max-transcode-long-side` | `CSVIEWER_MAX_TRANSCODE_LONG_SIDE` | `1920` | HLS 转码长边上限 |
| `--config` | `CSVIEWER_CONFIG` | `config.toml`（存在时） | TOML 配置 |

复制 [config.example.toml](config.example.toml) 为 `config.toml` 可按文件配置。`config.toml` 已被忽略，不会提交。

## API

| Method | Path | 说明 |
| --- | --- | --- |
| GET | `/healthz` | 健康状态、版本、FFmpeg 可用性 |
| GET | `/v1/session` | 创建会话，设置 HttpOnly Cookie，返回 CSRF token |
| GET | `/v1/capabilities` | 版本、Go 版本、FFmpeg 信息、features、limits |
| POST | `/v1/sources` | 注册本地路径并同步探测，返回 Source |
| POST | `/v1/uploads` | multipart 上传（拖拽/文件选择器），流式落盘并返回 Source |
| GET | `/v1/sources/{id}` | 查询已注册 Source 与 probe |
| DELETE | `/v1/sources/{id}` | 注销 Source，不删除源文件 |
| GET | `/v1/sources/{id}/stream` | 原始媒体直放，支持 Range/ETag |
| POST | `/v1/sources/{id}/sheets` | 生成或复用拼图（uniform/interval/scene/keyframe）；未命中返回 `202 + Job`，命中返回 `200 + Sheet` |
| GET | `/v1/sheets/{assetId}` | 拼图元数据（tiles、sheets） |
| GET | `/v1/assets/{assetId}` | 不可变 JPEG 资产，`Cache-Control: immutable` |
| POST | `/v1/sources/{id}/playback` | 创建播放决策与会话，返回 `direct`/`remux`/`hls`/`native_image`/`unsupported` |
| GET | `/v1/playback/{sid}/master.m3u8` | HLS 播放列表 |
| GET | `/v1/playback/{sid}/{file}` | HLS init/分片或 remux MP4，支持 Range |
| DELETE | `/v1/playback/{sid}` | 结束播放会话并清理临时文件 |
| GET | `/v1/jobs/{id}` | 任务状态、进度与结果 |
| GET | `/v1/jobs/{id}/events` | SSE 进度与终态事件 |
| DELETE | `/v1/jobs/{id}` | 取消任务，发送 `job.cancelled` |

拼图生成是异步任务：缓存未命中时返回 `202 + Job`，前端通过轮询或 SSE 获取进度，完成后结果包含完整 Sheet 元数据。

浏览器流程：先请求 `/v1/session`，后续 `/v1/*` 请求自动携带 Cookie；写请求需附加 `X-CSRF-Token`。非浏览器客户端可使用 `Authorization: Bearer <token>`，token 在启动时通过 stdout 握手 JSON 输出：

```json
{"port":8787,"token":"...","version":"x.y.z"}
```

日志写入 stderr，stdout 只用于该握手信息，供 Tauri sidecar 读取。

## 验证

```bash
task ci
```

该命令等价于：

```bash
task gen
git diff --exit-code
task lint
task test
task build
task smoke
task e2e
```

桌面壳单独验证：

```bash
task desktop:ci
```

它将构建 NSIS 安装包，运行 Rust 单测，并运行 `csviewer-desktop.exe --selftest`，检查 sidecar 握手、`/healthz` 与内嵌 UI。

## 安全边界

- 默认只监听 `127.0.0.1`
- 校验 `Host`，拒绝未知主机，降低 DNS rebinding 风险
- 浏览器使用 `HttpOnly; SameSite=Strict` 会话 Cookie + CSRF 双提交
- 全局安全响应头（CSP、nosniff、no-referrer、X-Frame-Options）
- 文件访问受允许根目录限制，默认只允许用户主目录；`EvalSymlinks` 后做前缀校验
- 读取本地文件只使用 `exec.Command` 参数数组，不经过 shell
- 上传流式写入缓存 `uploads/`，默认上限 50 GiB（`--max-upload-gb`），超限中断并清理；注销 Source 时删除上传副本

## 说明

- Go module 路径暂用 `contact-sheet-viewer`，配置远程仓库后可统一替换。
- `internal/webui/dist` 只提交 `.gitkeep`；`task build` 会把 `web/dist` 同步进去再编译。
- 当前 CI 在 Linux 上跑完整验证；Windows/macOS 开发使用同一组 Task 命令。桌面构建只在 Windows 上验证。

## License

[MIT](LICENSE) © 2026 lsq6815
