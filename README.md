# Contact Sheet Viewer

[![CI](https://github.com/lsq6815/contact-sheet-viewer/actions/workflows/ci.yml/badge.svg)](https://github.com/lsq6815/contact-sheet-viewer/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

Contact Sheet Viewer 是一个本地媒体审片工具：打开视频或动图后，一边播放，一边生成按时间、场景或关键帧采样的缩略图拼版（contact sheet）。你可以一眼看清整段素材的内容分布；视频中点击缩略图即可跳到对应时间点，动图会自动循环播放。它适合快速筛选素材、检查动图，以及预览 ProRes、HEVC、MKV 等浏览器不原生支持的格式；提供浏览器界面、命令行、Windows 桌面应用和 Android 应用，所有处理都在本机完成。

主要功能：

- **一眼浏览整段素材**：打开视频或动图后自动生成缩略图拼版，可按固定间隔、场景变化或关键帧重新采样；长素材也能快速定位，生成过程显示进度并可取消。
- **播放与拼图联动**：点击任意缩略图跳到对应时间，当前播放位置高亮；悬停可放大查看，支持逐帧、快捷键和全屏。
- **兼容专业格式**：ProRes、HEVC、MKV 等浏览器不原生支持的素材，会自动转换成可播放的视频。
- **按审片习惯调整视图**：12/24/48/96 格密度、列数可调，高分屏下自动使用更清晰的缩略图；可导出单页 JPEG，多页时打包为 zip。
- **打开方式灵活**：输入本地路径、使用系统文件选择器或直接拖拽；桌面版和 Android 版可直接选择本地文件。
- **动图与画面提示**：GIF/APNG/WebP 循环播放；高动态范围（HDR）、透明通道等特殊情况会给出提示。
- **本地优先**：默认只允许本机访问，文件读取限制在指定目录，不需要账号或上传到云端。
- **四种使用方式**：浏览器界面、命令行工具（探测素材、生成拼图、清理缓存）、Windows 桌面应用和 Android 应用；Android 版内置后端与自建 LGPL FFmpeg，可直接在手机上审片。

桌面自动更新、在服务器上运行等能力仍在规划中。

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
├── android/                  # Kotlin + WebView Android 壳（Gradle 工程）
├── scripts/android/          # Android 交叉编译、Gradle 与真机验证脚本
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
- Android 壳额外需要 JDK 17+、Android SDK（platform 36 / build-tools 36）、NDK 27、GNU make 与 `adb`；`ANDROID_HOME` 默认探测 `%LOCALAPPDATA%\Android\Sdk`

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

## Android 壳

`android/` 是一个独立的 Kotlin + 系统 WebView 工程。APK 启动时从 `nativeLibraryDir` 执行随包的 Go 后端 `libcsviewer.so`，读取 stdout 握手 JSON，并让 WebView 加载 `http://127.0.0.1:<port>/`；因此 Android 与桌面/Web 共用同一套 Cookie、CSRF、Range、上传与 HLS 链路。后端与 FFmpeg 以 `lib*.so` 放入 APK 的 `arm64-v8a` ABI，安装后由系统解压到可执行的 native library 目录。

```bash
task android:build    # 交叉编译 Go 与 LGPL FFmpeg，构建 debug APK
task android:apk      # 构建正式签名 release APK（需要 ANDROID_KEYSTORE_* 环境变量）
task android:test     # Kotlin 单元测试
task android:install  # adb install -r
task android:verify   # 真机端到端验证
```

产物：

- Debug APK：`dist/android/csviewer-debug.apk`
- Release APK：`dist/android/csviewer_<version>_android_arm64.apk`（`task android:apk` 生成，打包前用 `apksigner verify` 校验签名）
- FFmpeg/ffprobe：`android/app/src/main/jniLibs/arm64-v8a/libffmpeg.so`、`libffprobe.so`（构建产物，不提交）
- 验证证据：`.tmp/android-verify/`（报告、截图、logcat、拼图 JPEG，不提交）

APK 的 `versionName` / `versionCode` 直接读取根目录 `VERSION`（`versionCode = major * 10000 + minor * 100 + patch`，例如 `2.0.0` 对应 `20000`），不需要在 Gradle 中单独维护。release 签名由环境变量提供，缺失时 `assembleRelease` 只会产出未签名 APK，打包脚本会拒绝继续：

```bash
export ANDROID_KEYSTORE_PATH=/path/to/release.jks
export ANDROID_KEYSTORE_PASSWORD=...
export ANDROID_KEY_ALIAS=...
export ANDROID_KEY_PASSWORD=...
task android:apk
```

Android 构建脚本按主机自动选择 NDK 工具链（Linux/macOS 用 `linux-x86_64`/`darwin-x86_64`，Windows 用 `windows-x86_64` 并带 `.exe` 后缀），因此 CI 可以在 Linux runner 上完成交叉编译。

FFmpeg 由 `scripts/android/build-ffmpeg.sh` 使用 NDK 27 从固定版本源码交叉编译，禁用 GPL 组件与转码所需的 `libx264`；Android 端以直放/remux 与拼图为主，HLS 转码不是当前验证门。Go 后端在 Android 构建中使用 NDK clang 外部链接，FFmpeg 链接带 `-Wl,-z,max-page-size=16384`，三个原生库在 APK 中均为 16 KB ELF 对齐。Android 端媒体打开使用 WebView 的 `<input type=file>` 上传链路，不新增绕过允许根目录的读取路径。

真机验证需要 `ANDROID_HOME`（默认 `%LOCALAPPDATA%\Android\Sdk`）与一台已授权的 `adb` 设备。`task android:verify` 会安装 APK、启动应用、从 logcat 读取动态端口、`adb forward` 后检查 `/healthz` 与 UI、用 Cookie+CSRF 上传测试视频、取回拼图 JPEG、创建播放会话并保存设备截图；没有设备或应用崩溃时会失败，不会回退到模拟器。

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
| `task android:build` | 交叉编译 Go/FFmpeg 并构建 Android debug APK |
| `task android:apk` | 构建并打包正式签名的 Android release APK |
| `task android:test` | Android Kotlin 单元测试 |
| `task android:install` | 构建并通过 ADB 安装 debug APK |
| `task android:verify` | 构建、安装并在真机上验证健康检查、UI、拼图与播放 |
| `task android:ci` | Android 单测 + 真机验证 |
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
4. 若 tag 包含桌面壳（`desktop/src-tauri`），在 Windows runner 先运行 `task desktop:test`，再构建 NSIS 安装包。
5. 若 tag 包含 Android 打包脚本（`scripts/android/package-apk.sh`），在 Linux runner 用 NDK 交叉编译 Go 后端与 LGPL FFmpeg，构建 `arm64-v8a`、正式签名的 release APK。
6. 生成 `SHA256SUMS`，创建或更新对应 tag 的 GitHub Release。

APK 由 Gradle 使用以下 GitHub Actions secrets 签名；未配置时 `build-android` job 会明确失败，其余资产不受影响：

| Secret | 内容 |
| --- | --- |
| `ANDROID_KEYSTORE_BASE64` | release keystore 的 base64 编码 |
| `ANDROID_KEYSTORE_PASSWORD` | keystore 密码 |
| `ANDROID_KEY_ALIAS` | key alias |
| `ANDROID_KEY_PASSWORD` | key 密码 |

创建并配置 release keystore：

```bash
keytool -genkeypair -keystore csviewer-release.jks -alias csviewer \
  -keyalg RSA -keysize 4096 -validity 10000 -dname "CN=Contact Sheet Viewer"
base64 -w0 csviewer-release.jks > csviewer-release.jks.b64   # macOS: base64 -i csviewer-release.jks

gh secret set ANDROID_KEYSTORE_BASE64 < csviewer-release.jks.b64
gh secret set ANDROID_KEYSTORE_PASSWORD
gh secret set ANDROID_KEY_ALIAS --body csviewer
gh secret set ANDROID_KEY_PASSWORD
```

keystore 与 base64 文件不要提交（`.gitignore` 已忽略 `*.jks` / `*.keystore`），并妥善备份：更换签名后，已安装的旧版本无法直接覆盖升级。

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
| `--exit-on-stdin-close` | `CSVIEWER_EXIT_ON_STDIN_CLOSE` | `false` | stdin 关闭时退出，供桌面/Android 壳托管进程 |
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

Android 壳单独验证：

```bash
task android:ci
```

它运行 Kotlin 单测与真机端到端验证。真机门要求 ADB 设备在线，验证内容见上文「Android 壳」。

CI（`.github/workflows/ci.yml`）并行执行三个门禁：`verify`（Linux，`task ci`）、`desktop`（Windows，`task desktop:ci`）与 `android-test`（Linux，`task android:test`）。`android:ci` 中的 `android:verify` 依赖 ADB 与真实设备，不在托管 runner 上执行，仍是本地/发布前的人工门禁。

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
- 当前 CI 在 Linux 上跑完整验证与 Android 单测，并在 Windows 上跑桌面门禁；真机 Android 验证保持本地执行。Windows/macOS 开发使用同一组 Task 命令。

## License

[MIT](LICENSE) © 2026 lsq6815
