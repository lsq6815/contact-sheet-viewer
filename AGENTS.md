# AGENTS.md

本文件面向在此仓库工作的编码代理。开始任何改动前，先阅读 `docs/ARCHITECTURE.md` 与 `README.md`。

## 项目定位

Contact Sheet Viewer 是可运行的本地单用户审片工具，当前版本见根目录 `VERSION`（现为 2.0.0），已完成 M0–M3：health / capabilities / session、Source 路径注册与 ffprobe 探测、multipart 上传与流式落盘、原始媒体直放、uniform/interval/scene/keyframe 四种采样、内容寻址缓存、异步 jobs/SSE/取消、remux/HLS 转码、动图原生播放、能力协商、React 播放器与拼图网格、密度/列数控制、悬停预览、逐帧与快捷键、单页/多页导出、HDR tonemap/alpha 提示、`probe`/`sheet`/`cache clear` CLI、Tauri sidecar/原生文件对话框/单实例/NSIS 打包、Kotlin WebView Android 壳（内置 Go 后端与 LGPL FFmpeg）。自动更新、Docker 与服务端模式尚未实现，详见 `docs/ARCHITECTURE.md` §16.1。

- 架构与边界：`docs/ARCHITECTURE.md`（as-built 基线，未实现项见 §16.1）
- 安装、配置与命令：`README.md`
- 技术栈与版本：`README.md` 的「技术栈」表

## 环境

- Windows 开发环境使用 Git Bash；Taskfile 的任务显式指定 `sh: bash`。
- 依赖安装优先使用 Scoop（见全局 `AGENTS.md`）：

```bash
scoop install go task golangci-lint pnpm
```

- 基线工具链：Go 1.27+、Task 3.55+、golangci-lint 2.16+、pnpm 12+、Node 26+、FFmpeg/ffprobe（外置；探测、拼图与转码需要）。发布包不内置 FFmpeg，需用户自行安装或通过路径指定。
- 桌面壳额外需要 Rust（MSVC 工具链）、Microsoft C++ Build Tools 与 WebView2 Runtime；Windows 上可用 `scoop install rustup` 与 `winget install Microsoft.VisualStudio.2022.BuildTools` 安装。
- Android 壳额外需要 JDK 17+、Android SDK（platform 36、build-tools 36）、NDK 27、GNU make、Rust 不需要；`ANDROID_HOME` 默认探测 `%LOCALAPPDATA%\Android\Sdk`（非 Windows 主机用 `$ANDROID_HOME` 或 `$HOME/Android/Sdk`），也可显式设置。构建脚本按主机自动选择 NDK 工具链，Linux/macOS/Windows 均可交叉编译。真机验证需要 `adb`（`$ANDROID_HOME/platform-tools`）与一台已授权设备。
- Android 的 FFmpeg/ffprobe 由 `scripts/android/build-ffmpeg.sh` 用 NDK 从源码交叉编译并固定 SHA256；不要改用来源不明的预编译包。
- 桌面任务通过 `scripts/with-rust.sh` 查找 `cargo`，兼容 PATH 未刷新的 Scoop rustup 安装；脚本仍找不到时先重开终端。
- 网络受限时 Go 模块可使用 `GOPROXY=https://goproxy.cn,direct`；Playwright 浏览器可使用 `PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright`。这类环境配置不要写入仓库。
- `web/pnpm-workspace.yaml` 的 `allowBuilds.esbuild` 是 pnpm 12 安装前端依赖所必需的，不要删除。
- `web/package.json` 的 TypeScript 固定在 5.9.x，以匹配当前 `typescript-eslint` 的 peer 范围；升级前先验证 lint。

## 目录

```text
api/                  OpenAPI 契约与 oapi-codegen 配置
cmd/csviewer/         进程入口（serve / probe / sheet / cache / version / help）
cmd/bumpversion/      版本升级工具（版本、CHANGELOG、生成客户端、commit、tag）
desktop/              Tauri v2 桌面壳（sidecar、原生对话框、单实例、NSIS）
android/              Kotlin + WebView Android 壳（Gradle、内置 Go 后端与 FFmpeg）
scripts/android/      Android 交叉编译、Gradle 与真机验证脚本
docs/                 ARCHITECTURE.md（as-built 架构基线与后续项）
internal/api/         路由、中间件、strict handler、SSE
internal/api/gen/     生成的 Go API 代码（禁止手改）
internal/cache/       内容寻址拼图与 remux 媒体缓存
internal/cli/         probe / sheet / cache clear 子命令
internal/config/      flag > env > TOML > 默认值
internal/jobs/        任务队列、worker、进度、取消与 SSE 事件
internal/media/       ffprobe 调用、探测模型与播放建议
internal/platform/    FFmpeg/编码器/HDR 能力发现、打开浏览器
internal/playback/    播放决策、remux、HLS 会话与清理
internal/session/     内存会话与 CSRF
internal/sheet/       四种采样策略、抽帧、JPEG 拼图与分页
internal/sources/     路径校验、指纹、LRU Source 注册表
internal/uploads/     浏览器上传流式落盘、文件名清洗与清理
internal/version/     semver、版本文件/CHANGELOG 同步、Git 发布
internal/webui/       go:embed 前端产物与 SPA fallback
web/                  React 应用、Orval 配置、Playwright（e2e/）
.github/workflows/    ci.yml（Linux task ci、Windows desktop:ci、Linux android:test）与 release.yml（tag 发布）
config.example.toml   TOML 配置示例
Taskfile.yml          任务入口（dev/gen/lint/test/build/ci/desktop:*）
go.mod / go.sum       Go 模块与依赖锁定
VERSION               权威版本号
CHANGELOG.md          版本变更记录（bump-version 自动维护）
scripts/smoke.sh      二进制 HTTP/UI 冒烟
scripts/with-rust.sh  定位 cargo，兼容 Scoop rustup
```

## 常用命令

| 命令 | 用途 |
| --- | --- |
| `task dev` | 并行启动 Go 后端（8787）与 Vite（5173） |
| `task gen` | 从 OpenAPI 生成 Go strict server 与 TS 客户端 |
| `task bump-version -- patch` | 升级版本、写入 CHANGELOG、生成客户端、提交并打 `vX.Y.Z` tag |
| `task version:check` | 校验 VERSION、Taskfile、package.json、OpenAPI 与 CHANGELOG 最新小节一致（lint 已包含） |
| `task fmt` | gofmt + Prettier |
| `task lint` | gofmt 检查、版本一致性、go vet、golangci-lint、ESLint、Prettier、tsc |
| `task test` | Go 单测 + Vitest |
| `task build` | 构建前端、同步 embed 目录、编译 `dist/csviewer(.exe)` |
| `task smoke` | 启动二进制并校验 health / session / capabilities / 内嵌 UI |
| `task e2e` | Playwright 覆盖打开/上传、拼图/播放/seek、转码与动图、采样/密度/悬停/逐帧/导出、HDR/alpha |
| `task desktop:install` | 安装 Tauri CLI 依赖 |
| `task desktop:sidecar` | 构建并暂存 sidecar |
| `task desktop:dev` | 启动 Tauri 桌面窗口（自动构建 sidecar） |
| `task desktop:build` | 构建桌面 exe 与 NSIS 安装包 |
| `task desktop:test` | Rust 单元测试（含 sidecar 握手解析） |
| `task desktop:selftest` | 运行打包 exe 的 sidecar 自检 |
| `task desktop:ci` | 桌面测试 + 构建 + 自检 |
| `task android:build` | 交叉编译 Go/FFmpeg 并构建 Android debug APK |
| `task android:apk` | 构建并打包正式签名的 Android release APK（`ANDROID_KEYSTORE_*`） |
| `task android:test` | Android Kotlin 单元测试 |
| `task android:install` | 构建并通过 ADB 安装 debug APK |
| `task android:verify` | 构建、安装并在真机上验证健康检查、UI、拼图与播放 |
| `task android:ci` | Android 单测 + 真机验证 |
| `task ci` | gen + diff 检查 + lint + test + build + smoke + e2e |

## 开发规则

### 契约先行

1. 先修改 `api/openapi.yaml`。
2. 运行 `task gen`，同时更新 Go strict server 与 TypeScript 客户端。
3. 禁止手改 `internal/api/gen/api.gen.go` 与 `web/src/lib/api/generated.ts`；所有接口变化必须从契约生成。
4. 生成代码与 `web/pnpm-lock.yaml`、`go.sum` 需要提交。运行 `task ci` 前先提交生成结果，避免 `git diff --exit-code` 失败。

### 后端

- 保持 `CGO_ENABLED=0`，不引入需要 CGO 的依赖，保证交叉编译与单二进制分发。
- 配置优先级固定为 CLI flag > 环境变量 > TOML > 默认值；新增配置同时补测试。
- 日志使用 `log/slog`，请求日志必须带 `request_id`；不要往 stdout 写日志（stdout 保留给 sidecar 握手 JSON）。
- 新增端点必须实现生成的 `StrictServerInterface`，不要在生成路由之外重复注册同一路径。
- 修改安全中间件时保持默认严格：仅回环监听、Host/Origin 白名单、`SameSite=Strict` Cookie + CSRF、CSP 等响应头。测试中可以构造拒绝场景，但不要为了让测试通过而放宽默认策略。

### 前端

- 服务端状态使用 TanStack Query；高频播放器状态使用 Zustand。
- API 调用使用生成的客户端与 `web/src/lib/api/http.ts` 的 `customFetch`，它会带上 Cookie、CSRF 与响应包装。
- 样式使用 Tailwind CSS；保持深色、紧凑的审片工具风格。
- 拼图参数在 `web/src/lib/contact-sheet`，悬停/导出在 `web/src/features/contact-sheet`，逐帧/快捷键在 `web/src/features/player`，浏览器能力上报在 `web/src/lib/playback`；优先纯函数或 hook，并用 Vitest 覆盖。
- 拼图网格当前是全量 DOM + 绝对定位按钮，不使用虚拟滚动或组件库；大规模网格优化前先更新架构文档。
- 页面不得产生 console error；Playwright 冒烟会检查。
- 桌面模式通过 `web/src/lib/desktop.ts` 检测 Tauri 运行时并调用原生对话框；浏览器模式保持原有上传/路径输入。

### 桌面壳

- `desktop/` 使用 Tauri v2；主窗口加载 sidecar 提供的 `http://127.0.0.1:<port>/`，保持同源 Cookie、CSRF、Range 与 HLS 链路，不要改成 iframe 或跨源 Bearer 方案。
- sidecar 必须以 `serve --port 0 --open=false` 启动，读取 stdout 单行握手 JSON；日志留在 stderr，stdout 不得写入其他内容。
- 退出时终止 sidecar 进程树；第二次启动通过 `tauri-plugin-single-instance` 聚焦已有窗口，不启动第二个 sidecar。
- CSP 只允许在桌面模式（`CSVIEWER_DESKTOP=1`）追加 Tauri IPC 所需的 `connect-src ipc: http://ipc.localhost`，其他安全默认值不得放宽。
- 原生文件对话框选中的路径通过 `POST /v1/sources` 注册；不要为桌面壳新增绕过允许根目录的读取路径。
- 桌面构建用 `task desktop:build`，验证用 `task desktop:ci`（Rust 单测 + 构建 + selftest）；`desktop/src-tauri/binaries/`、`target/` 与 `gen/` 不提交。

### Android 壳

- `android/` 是独立的 Kotlin + 系统 WebView 工程；启动时从 `applicationInfo.nativeLibraryDir` 执行 `libcsviewer.so`，WebView 加载其动态端口 `http://127.0.0.1:<port>/`，保持同源 Cookie/CSRF/Range/HLS 链路。
- Go 后端与 FFmpeg/ffprobe 以 `lib*.so` 形式放入 `android/app/src/main/jniLibs/arm64-v8a/`，通过 `packaging.jniLibs.useLegacyPackaging = true` 保证安装后可执行；这些二进制是构建产物，不提交。
- FFmpeg 只使用自建 LGPL 静态构建，不启用 GPL 组件；不要在 Android 端新增绕过 `internal/sources` 允许根目录的读取路径。
- Android 16+ 要求原生库 16 KB 对齐：FFmpeg 链接带 `-Wl,-z,max-page-size=16384`；Go 后端为外部链接（仅 Android 构建使用 `CGO_ENABLED=1` + NDK clang），桌面与其他构建仍保持 `CGO_ENABLED=0`。修改链接方式时用 `llvm-readelf -l` 确认 LOAD 段 `0x4000`。
- FFmpeg 的 `ffbuild/library.mak` 必须通过 `scripts/android/ffmpeg-library-rsp.patch` 使用 `$(file ...)` 响应文件归档，避免 Windows 命令行长度限制；构架脚本会自动应用该补丁。
- 后端通过 `serve --port 0 --open=false --exit-on-stdin-close` 启动，父进程退出时 stdin 关闭并触发优雅关闭；stdout 只用于握手 JSON。
- Android 默认只监听 `127.0.0.1`，不放开 LAN、不加明文全局放行；`network_security_config` 只允许回环明文。
- 构建用 `task android:build`，验证用 `task android:verify`（真实设备 + ADB）；不得用模拟器或伪造截图代替。CI 只运行 `task android:test`，真机验证保留为本地/发布前门禁。发布用 `task android:apk`：APK 的 `versionName`/`versionCode` 由根目录 `VERSION` 推导，release 签名从 `ANDROID_KEYSTORE_PATH`、`ANDROID_KEYSTORE_PASSWORD`、`ANDROID_KEY_ALIAS`、`ANDROID_KEY_PASSWORD` 读取，打包脚本会用 `apksigner verify` 拒绝未签名产物；keystore 不提交（`.gitignore` 已忽略 `*.jks`/`*.keystore`）。

### 版本

- 根目录 `VERSION` 是权威版本源；`Taskfile.yml`、`web/package.json`、`api/openapi.yaml` 的版本必须与它一致。
- 发布使用 `task bump-version -- patch|minor|major|auto|X.Y.Z`：更新版本、按 Conventional Commits 写入 `CHANGELOG.md` 新小节、运行 `task gen`、创建提交与注解 tag，不 push 远程。提交/打 tag 前要求工作树干净且已配置 `git user.name` / `user.email`。
- 预演与拆分：`--dry-run` 只展示变更；`--no-git` 更新文件并生成客户端，但不提交、不打 tag。
- 推送 `v*` tag 会触发 `.github/workflows/release.yml`：校验 tag 与 `VERSION`、运行 `task ci`、构建 CLI 多平台压缩包、（存在 `desktop/` 时）先运行 `task desktop:test` 再构建 Windows NSIS 安装包与（tag 含 `scripts/android/package-apk.sh` 时）在 Linux runner 交叉编译的签名 release APK，并创建 GitHub Release。APK 签名的 4 个 secret 为 `ANDROID_KEYSTORE_BASE64`、`ANDROID_KEYSTORE_PASSWORD`、`ANDROID_KEY_ALIAS`、`ANDROID_KEY_PASSWORD`，缺失时 `build-android` job 失败。已有 tag 用 `gh workflow run release.yml -f tag=vX.Y.Z` 补发；旧 tag 可加 `-f run_tests=false` 只构建产物。
- `auto` 按 Conventional Commits 推导：`feat` → minor，`fix`/`perf` → patch，`!` 或 `BREAKING CHANGE` → major，其余类型不升级；扫描最近 `v*` tag，没有 tag 时从最后一次修改 `VERSION` 的提交开始。
- `CHANGELOG.md` 采用 Keep a Changelog 格式；新小节从最近 `v*` tag 之后的提交生成，`chore`/`docs`/`test`/`style`/`build`/`ci` 不写入，breaking change 标记 `**BREAKING**`。
- 不要只手工修改其中一处版本；`task version:check` 会在 lint 中校验版本声明与 CHANGELOG 最新小节的一致性（CHANGELOG 不存在时跳过，兼容旧 tag 补发）。

### 测试与质量

- 行为变化必须补测试：后端优先 Go `httptest`，前端优先 Vitest + Testing Library，跨层流程加 Playwright。
- 不得删除测试、跳过检查或降低阈值来让命令通过。
- 提交前运行 `task ci`；桌面改动额外运行 `task desktop:ci`，Android 改动额外运行 `task android:test` 与 `task android:verify`。CI 并行执行 `task ci`（Linux）、`task desktop:ci`（Windows）与 `task android:test`（Linux）；`android:verify` 依赖真实设备，仅在本地执行。
- 格式化以 `task fmt` 为准；Go 使用 gofmt，前端使用 Prettier。

### 范围

- 未经明确要求，不要实现自动更新、Docker 或服务端模式；这些属于后续里程碑。路径注册、上传、探测、直放、四种采样、密度/悬停/逐帧/导出、jobs/SSE/取消、remux/HLS、动图与 HDR/alpha 处理、CLI、桌面壳与 Android 壳已经实现。
- 拼图是异步任务：命中缓存返回 200 + Sheet；未命中提交 job 并返回 202，前端通过轮询或 SSE 获取进度与结果。同类同 Source 任务由 jobs 队列串行执行。
- 本地文件访问必须经过 `internal/sources` 的允许根目录校验；不要新增绕过白名单的文件读取路径。只有服务端自写的上传副本（`internal/uploads`）可以通过 `RegisterStored` 跳过白名单。
- 不要修改 `docs/ARCHITECTURE.md` 作为实现取巧手段；架构变化先讨论并单独更新文档。当前文档是 as-built 基线，未实现项统一放在 §16.1，不要删除后续项来掩盖未实现能力。
- 不要提交 `dist/`、`web/dist/`、`internal/webui/dist/` 的构建产物、`android/app/build/`、`android/app/src/main/jniLibs/`、`android/.gradle/`、`android/.cache/`、`android/local.properties`、`desktop/src-tauri/target/`、`desktop/src-tauri/binaries/`、`desktop/src-tauri/gen/`、`node_modules/`、`.tmp/`、Playwright 报告或本地 `config.toml`。
- 不要修改全局 Git 配置，不要 push 远程，除非用户明确要求。
