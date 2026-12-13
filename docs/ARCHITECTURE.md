# Contact Sheet Viewer 技术架构

| 项目 | 内容 |
| --- | --- |
| 文档版本 | 1.0（As-built） |
| 日期 | 2026-12-13 |
| 状态 | M0–M3 已实现，对应 v1.0.0 |
| 适用范围 | 产品定义、后端核心、Web 前端、CLI、Tauri 桌面壳、API 契约、构建与分发 |

## 1. 文档说明

### 1.1 目的

本文档定义 Contact Sheet Viewer 的整体技术架构，作为后续开发、评审和扩展的共同基线。它回答四个问题：

1. 产品要做成什么形态，核心流程是什么。
2. 前后端如何拆分，边界在哪里。
3. 为什么选择当前技术栈，备选方案是什么。
4. 如何保证后端可移植、可被未来不同前端复用。

本文档同时是设计基线与现状基线：已实现能力用现在时描述，尚未实现的能力统一列在 §16.1「已知偏差与后续项」。架构变化必须与实现在同一次更新中反映。

### 1.2 读者

后端、前端、CLI 与桌面壳开发者，未来的移动端开发者，以及负责构建分发的维护者。

### 1.3 范围与非目标

**本文档覆盖**

- 本地单用户形态的完整链路：打开媒体 → 探测 → 播放 → 生成并浏览 contact sheet。
- 后端 HTTP API 契约、媒体处理管线、缓存与任务模型。
- Web 前端架构与关键交互。
- CLI 与 Tauri 桌面壳的复用方式、sidecar 生命周期与打包。
- 跨平台构建、FFmpeg 依赖管理和测试策略。

**v1 非目标**

- 视频剪辑、裁剪、合成、导出视频等 NLE 能力。
- 多用户账号、权限、云端存储、团队协作。
- 移动端原生 App、DRM、字幕编辑。
- 完整的色彩管理（HDR 仅做预览与提示，不做校色）。
- 音频波形编辑（后续可作为独立面板加入）。

### 1.4 需求映射

| 原始需求 | 对应设计 |
| --- | --- |
| 加载视频/动图并播放 | §6.8 播放策略、§8.4 播放器 |
| 同时显示 contact sheet | §6.6–6.7 采样与拼图、§8.5 网格 |
| 前后端分离，后端可移植 | §4 总体架构、§7 API、§10 多前端策略 |
| Web + Tauri + CLI，未来移动端 | §5.3 前端选型、§10 多前端策略 |

## 2. 产品定义

### 2.1 核心概念

- **Source（媒体源）**：用户打开的一个视频或动图文件，是后端所有操作的输入。
- **Contact Sheet（接触印相表）**：按时间均匀（或按场景、关键帧）抽取若干帧，按网格排列成一张或多张图片，用于快速浏览整段内容。每个格子称为 **Tile**。
- **Playback Session（播放会话）**：后端针对某个 Source 决定直放、重封装或转码，并返回前端可播放的 URL。
- **Asset（资产）**：由后端生成并缓存的不可变产物，例如拼图图片、元数据 JSON。
- **Job（任务）**：耗时操作（拼图、转码）的异步执行单元，支持进度上报与取消。

### 2.2 核心流程

```
选择文件 → 后端探测元数据 → 展示播放器 + 生成首屏 contact sheet
        → 播放/暂停/逐帧 → 点击或悬停格子跳转 → 调整密度/采样方式
```

### 2.3 典型场景

- **视频审片**：快速判断一条素材的内容分布，点击缩略图定位到具体时间点。
- **动图检查**：查看 GIF/APNG/WebP 的循环内容与帧分布。
- **素材浏览**：在本地素材库中快速预览 ProRes、HEVC、MKV 等浏览器不原生支持的格式。
- **长视频导航**：用 contact sheet 代替反复拖拽进度条。

### 2.4 成功标准

- 打开常见视频后 3 秒内看到首屏拼图，且可以立即播放。
- 点击任意格子能准确跳转到对应时间点。
- 浏览器不支持的格式可以通过转码兜底预览，并有明确进度反馈。
- 后端可作为独立进程运行，Tauri 桌面壳与 CLI 已接入，移动端后续无需修改核心即可接入。

## 3. 需求拆解

### 3.1 功能需求

| 编号 | 需求 | 优先级 |
| --- | --- | --- |
| FR-1 | 通过本地路径或上传打开媒体文件，显示名称、时长、分辨率、帧率、编码信息 | P0 |
| FR-2 | 播放视频；动图以原生循环方式展示 | P0 |
| FR-3 | 生成并按网格展示 contact sheet，格子显示时间码 | P0 |
| FR-4 | 点击格子跳转到对应时间；播放器与拼图联动高亮 | P0 |
| FR-5 | 调整拼图密度（数量/列数/缩略图宽度）与采样方式 | P1 |
| FR-6 | 浏览器不支持的格式自动重封装或转码播放 | P1 |
| FR-7 | 拼图/转码任务显示进度，可取消 | P1 |
| FR-8 | 场景切换采样、关键帧采样、悬停预览、导出拼图 | P2 |
| FR-9 | 逐帧前进/后退（视频） | P2 |

### 3.2 非功能需求

| 编号 | 需求 | 目标 |
| --- | --- | --- |
| NFR-1 | 可移植性 | Windows/macOS/Linux 单一 Go 二进制，`CGO_ENABLED=0`，无系统级运行时依赖（FFmpeg 可外置） |
| NFR-2 | 可复用性 | 后端通过版本化 HTTP API 暴露能力，附 OpenAPI 契约与生成 SDK |
| NFR-3 | 性能 | 见 §11，首屏拼图 < 3s，缓存命中 < 150ms |
| NFR-4 | 安全 | 仅监听回环地址，路径白名单，会话 token，防 DNS rebinding 与 CSRF |
| NFR-5 | 可维护性 | 模块边界清晰，纯 Go 依赖，契约先行，关键路径有集成测试 |
| NFR-6 | 兼容性 | 支持现代 Chromium、Firefox、Safari 最近两个大版本 |

### 3.3 约束

- 媒体解码/编码统一委托给 FFmpeg/ffprobe，不在 Go 内实现编解码。
- 本地单用户，不做登录体系；但 API 设计保留未来服务端化的空间。
- 前端只依赖标准浏览器能力（HTMLMediaElement、MSE、Canvas），不要求浏览器插件。

## 4. 总体架构

### 4.1 组件图

```
┌─────────────────────────────────────────────────────────────┐
│ Web UI（React + TypeScript + Vite）                          │
│ 播放器 · 时间轴 · contact sheet 网格 · 设置/进度              │
└──────────────────────────┬──────────────────────────────────┘
                           │ HTTP/JSON + SSE（localhost）
                           │ Range 请求、Cookie 会话
┌──────────────────────────▼──────────────────────────────────┐
│ csviewer（Go 单二进制）                                      │
│                                                             │
│  api 层 ── sources ── media(probe) ── sheet ── playback      │
│              │            │              │          │        │
│           cache ◄──── jobs/worker ◄─────┘          │        │
│              │                                      │        │
│         webui（embed 前端构建产物，SPA fallback）    │        │
└──────────┬───────────────────────────┬──────────────────────┘
           │ exec + progress           │ 读写
┌──────────▼──────────┐      ┌─────────▼─────────────────────┐
│ ffmpeg / ffprobe    │      │ 源文件 / 缓存目录 / 临时目录   │
└─────────────────────┘      └───────────────────────────────┘
```

其他前端复用同一层 HTTP API：

```
Tauri 桌面壳（M3 已实现） ─┐
CLI 工具（M3 已实现） ──────┼──→ /v1 HTTP API ──→ 同一 core
移动端（后续） ────────────┘
```

### 4.2 职责边界

| 组件 | 负责 | 不负责 |
| --- | --- | --- |
| Web UI / Tauri 桌面壳 | 播放、渲染网格、交互、本地偏好、桌面窗口生命周期 | 解码/转码、文件系统访问 |
| Go core | 探测、采样、拼图、转码、缓存、任务、鉴权 | 像素级播放渲染 |
| CLI | 直接复用 Go core 的 probe、sheet、cache clear | 启动 HTTP 服务 |
| FFmpeg | 解封装、解码、缩放、编码、HLS 切片 | 业务编排、缓存策略 |
| 文件系统 | 源文件与不可变资产 | 元数据索引（由 core 管理） |

### 4.3 架构原则

1. **契约先行**：`api/openapi.yaml` 是前后端唯一契约，Go 服务端与 TS 客户端均由它生成。
2. **本地优先**：默认只监听 `127.0.0.1`，直接读本地文件；上传只是兜底入口。
3. **薄核心、厚 FFmpeg**：Go 只做编排与 I/O，媒体能力以 FFmpeg 构建实际能力为准。
4. **能力协商**：前端上报解码能力，后端决定直放/重封装/转码；`/v1/capabilities` 暴露服务端能力。
5. **纯 Go 构建**：不引入 CGO 依赖，保证交叉编译与单二进制分发。
6. **不可变资产**：所有生成结果按内容寻址、只读缓存，便于并发与多前端复用。
7. **渐进增强**：动图先用原生 `<img>`，逐帧控制等增强能力后续通过 WebCodecs 或服务端逐帧接口补充。

## 5. 技术选型

### 5.1 选型总表

| 层 | 选择 | 版本基线 | 理由 | 主要备选 |
| --- | --- | --- | --- | --- |
| 后端语言 | Go | 1.27+ | 单二进制、交叉编译、并发任务模型、启动快 | Python/FastAPI、Rust/Axum、Node/TS |
| HTTP 路由 | chi | v5 | 轻量、标准 `net/http` 兼容、中间件生态成熟 | 标准库 ServeMux、gin、echo |
| API 契约 | OpenAPI 3.1 + oapi-codegen | 最新稳定 | 契约先行，严格服务端类型，生成 TS 客户端 | Huma（code-first）、gRPC |
| 媒体引擎 | FFmpeg / ffprobe | 6.0+（本机 9.1） | 格式覆盖最广，硬件编码与 HLS 成熟 | GStreamer、libav 绑定、ffmpeg.wasm |
| 前端框架 | React + TypeScript | React 19+ | 播放器/虚拟列表/组件生态最全 | Vue 3、Svelte 5 |
| 构建工具 | Vite | 最新稳定 | 启动快、代理简单、产物可 embed | Next.js、Rspack |
| 服务端状态 | TanStack Query | v5 | 缓存、重试、任务轮询/失效模型成熟 | SWR、RTK Query |
| 客户端状态 | Zustand | v5 | 播放器瞬时状态轻量、无样板 | Redux Toolkit、Jotai |
| 样式 | Tailwind CSS | 4.x | 快速搭建、与现有深色紧凑风格一致 | MUI、Chakra、CSS Modules |
| 导出打包 | fflate | 最新稳定 | 多页拼图在浏览器侧打包 zip，无需后端端点 | JSZip、服务端打包 |
| HLS 播放 | hls.js | v1 | 非 Safari 浏览器的 MSE HLS 事实标准 | 原生 HLS（仅 Safari）、dash.js |
| 图标 | lucide-react | 最新稳定 | 轻量、风格统一 | 自绘 SVG |
| 桌面壳 | Tauri v2 | v2 | 复用系统 WebView，体积小于 Electron；sidecar 与原生对话框成熟 | Electron、Wails |
| 日志 | log/slog | 标准库 | 结构化、零依赖 | zap、zerolog |
| 测试 | Go testing + Vitest + Playwright | 最新稳定 | 覆盖单元、契约、端到端 | Testify、Jest、Cypress |

### 5.2 后端：Go + chi + oapi-codegen

**选择理由**

- 单一二进制、`CGO_ENABLED=0` 交叉编译，天然适合本地 sidecar 与桌面壳。
- `net/http` 的 Range、SSE、静态文件能力足够，不需要重型框架。
- 并发模型适合「多个 FFmpeg 子进程 + 任务队列 + 进度聚合」。
- 标准库 `image/jpeg` 可直接完成拼图合成，避免 CGO 图像库。

**代价与约束**

- 需要自行编写更多编排代码（相比 Python 生态）。
- 不使用依赖 CGO 的库（如 go-sqlite3、部分 WebP 编码器），以保证交叉编译。
- 错误处理样板较多，通过统一错误包装与中间件收敛。

**为什么不用其他语言**

- Python/FastAPI：开发快，但分发需要解释器/PyInstaller，sidecar 体验与冷启动不如 Go。
- Rust/Axum：性能与二进制最佳，但开发成本高，对本项目 FFmpeg 主导的 I/O 场景收益有限。
- Node/TS：可与前端共享类型，但运行时依赖 Node，单二进制分发不占优。

### 5.3 前端：React + TypeScript + Vite

- React 生态在「视频播放器控制、缩略图网格、可访问组件」上最成熟，降低首版风险。
- Vite 开发服务器通过 `/v1` 代理直连本地后端，生产构建产物由 Go `embed` 提供，前后端同源，简化 Cookie 与 CORS。
- TanStack Query 管理服务端状态（source、sheet、job），Zustand 只保存高频变化的播放器状态，避免全局重渲染。
- Tailwind CSS 负责深色、紧凑的审片工具样式；不引入组件库，减少体积与样式覆盖成本。
- hls.js 作为转码兜底播放器，Safari 可走原生 HLS。

**不选 Next.js 的原因**：本项目是纯本地 SPA，不需要 SSR/文件路由；静态产物 embed 进二进制更简单。

### 5.4 媒体：外置 FFmpeg

- 启动时按 `--ffmpeg` / `FFMPEG_PATH` → 可执行文件同目录 `bin/` → `PATH` 的顺序发现 `ffmpeg`/`ffprobe`。
- 启动时探测版本、可用编码器、硬件加速，写入 `/v1/capabilities`，前端据此隐藏不可用选项。
- 兼容性判定以实际构建为准，不假设某个编码器一定存在（尤其是发行版 FFmpeg）。
- 不采用 ffmpeg.wasm：大文件、专业格式与硬件编码都不适用。

### 5.5 存储：文件系统 + JSON，不引入数据库

- 单机单用户、数据量有限，内存注册表 + 不可变文件缓存足够。
- 缓存元数据使用 JSON，便于调试与迁移。
- 避免 CGO SQLite；若未来需要媒体库、历史记录、全文搜索，再引入纯 Go 的 `modernc.org/sqlite` 或 bbolt。
- 上传文件与生成资产分离目录，便于配额与清理。

### 5.6 被否决的方案

| 方案 | 否决原因 |
| --- | --- |
| Electron 一体化 | 体积大、内存高；当前需求是 Web 端，Tauri 已作为桌面壳采用，更轻 |
| 后端直接绑定 libav（CGO） | 交叉编译与分发复杂，FFmpeg CLI 已覆盖需求 |
| 前端用 WebCodecs 全量解码 | 浏览器支持不一致，长视频/专业格式不现实 |
| 拼图在浏览器生成 | 需要先把视频帧传到前端，浪费带宽与内存；缓存也无法共享 |
| 服务端把时间码烧进图片 | 字体依赖、跨平台差异、无法随 UI 缩放；改由前端叠加 |
| gRPC | 浏览器支持需要代理，调试成本高；REST + SSE 足够 |

## 6. 后端架构

### 6.1 分层

```
cmd/csviewer            进程入口、子命令分发、配置、启动/关闭
cmd/bumpversion         版本升级工具
internal/api            chi 路由、中间件、strict handler、SSE、鉴权
internal/api/gen        生成的 Go strict server（禁止手改）
internal/session        内存会话与 CSRF
internal/sources        注册表、路径校验、指纹、生命周期
internal/media          ffprobe 调用、探测模型、兼容性映射
internal/sheet          四种采样策略、FFmpeg 抽帧、Go 拼图合成
internal/playback       直放/重封装/HLS 决策、会话与清理
internal/jobs           任务队列、worker、进度、取消与事件订阅
internal/cache          内容寻址拼图与 remux 媒体缓存
internal/uploads        浏览器上传流式落盘与清理
internal/cli            probe / sheet / cache clear 子命令
internal/config         配置加载与校验
internal/platform       FFmpeg 发现、编码器与 HDR 能力探测、打开浏览器
internal/version        semver、版本文件与 CHANGELOG 同步、Git 发布
internal/webui          embed 前端产物、SPA fallback
desktop/                Tauri v2 桌面壳（sidecar、原生对话框、单实例、NSIS）
```

依赖方向：`api → {sources, sheet, playback, jobs, cache, session, uploads, platform}`；`sheet/playback → media/jobs/cache`；`media`、`platform` 为底层能力；`cli` 直接复用 core 包。禁止反向依赖。

### 6.2 建议目录结构

```
contact-sheet-viewer/
├── api/
│   ├── openapi.yaml      # 契约唯一来源
│   └── oapi-codegen.yaml
├── cmd/
│   ├── csviewer/         # serve / probe / sheet / cache / version / help
│   └── bumpversion/      # 版本升级工具
├── internal/
│   ├── api/              # router.go, server.go, middleware.go, 生成的 gen/
│   ├── cache/            # store.go（内容寻址、原子写）
│   ├── cli/              # probe.go, sheet.go, cache.go
│   ├── config/           # flag > env > TOML > 默认值
│   ├── jobs/             # queue、worker、进度、取消、事件订阅
│   ├── media/            # ffprobe 调用、探测模型、播放建议
│   ├── platform/         # ffmpeg.go, browser.go
│   ├── playback/         # decide.go, service.go（remux/HLS/会话清理）
│   ├── session/          # 内存会话与 CSRF
│   ├── sheet/            # sampling.go, extract.go, sheet.go
│   ├── sources/          # registry.go（路径校验、指纹、LRU）
│   ├── uploads/          # store.go（流式落盘与清理）
│   ├── version/          # semver、CHANGELOG、Git 发布
│   └── webui/            # embed.go、dist/（构建产物，gitignore）
├── desktop/              # Tauri v2 桌面壳
├── web/                  # React 应用、Orval 配置、Playwright
├── docs/ARCHITECTURE.md
├── scripts/              # smoke.sh、with-rust.sh
├── Taskfile.yml
├── VERSION
├── CHANGELOG.md
└── go.mod
```

> `go:embed` 不能引用父目录，因此发布构建需先把 `web/dist` 复制到 `internal/webui/dist`，由 Taskfile 统一处理。

### 6.3 启动流程

1. 解析 flag/env/`config.toml`，确定端口、缓存目录、允许根目录、FFmpeg 路径。
2. 发现并验证 `ffmpeg`/`ffprobe`，探测 H.264 硬件编码器与 HDR tonemap 能力；缺失时服务仍可启动，但注册 Source、拼图与转码会返回 `ffmpeg_unavailable`，能力面板展示实际状态。
3. 初始化缓存目录 `sheets/`、`media/`、`tmp/`；清理上一次运行遗留的 `playback/`；清理 `uploads/` 中超过 24 小时的残留（上传目录在首次上传时创建）。
4. 加载或生成 Bearer token（默认每次启动随机，不落盘），初始化 12 小时有效的内存会话与 CSRF 存储，启动 HTTP 服务；若 `--port 0`，由内核分配端口。
5. 向 stdout 输出握手 JSON（端口、token、版本）；启动日志与 FFmpeg 信息写 stderr；`--open` 时调用系统浏览器。
6. 优雅关闭：取消所有 job、终止 FFmpeg 子进程、结束播放会话、清理临时目录并关闭 SSE。

端口默认 `8787`；被占用时给出明确错误，`--port 0` 自动选择空闲端口。Sidecar 模式通过 stdout 输出一行 JSON 握手信息：

```json
{"port":54321,"token":"...","version":"x.y.z"}
```

桌面壳以 `CSVIEWER_DESKTOP=1` 启动 sidecar，服务端仅在此模式下向 CSP 的 `connect-src` 追加 Tauri IPC 所需的 `ipc: http://ipc.localhost`。

### 6.4 Source 注册与指纹

- `POST /v1/sources {path}`：规范化为绝对路径，`EvalSymlinks` 后校验是否位于允许根目录内；拒绝设备路径、UNC 越权路径与目录。
- 快速元数据：`os.Stat` 取 size/mtime；`ffprobe` 同步探测（通常 < 300ms），返回完整 Source。
- 指纹（用于缓存键）：`sha256(前 1MiB || 后 1MiB || size || mtime)`，避免对大文件全量哈希；文件内容变化但 size/mtime 不变的概率在本场景可接受。可选的完整哈希属于后续项，当前不计算。
- Source ID 使用带前缀的随机 ID（`src_` + 128 位随机十六进制），注册表按 LRU 保留最近 N 个（默认 32）；删除只注销，不删除源文件。
- 同一路径重复打开时复用已有 Source；路径失效时返回 `source_not_found` 并提示重新定位。

### 6.5 探测与兼容性判定

`ffprobe -v error -print_format json -show_format -show_streams -show_chapters <path>`，解析为内部模型：

```json
{
  "kind": "video | animated_image | audio_only",
  "duration": 12.345,
  "formatName": "mov,mp4,m4a,3gp,3g2,mj2",
  "video": {
    "codec": "prores",
    "profile": "4444",
    "width": 3840,
    "height": 2160,
    "fps": 23.976,
    "rotation": 0,
    "pixFmt": "yuv444p10le",
    "colorTransfer": "bt709",
    "hasAlpha": true
  },
  "audio": {"codec": "pcm_s16le", "sampleRate": 48000, "channels": 2}
}
```

要点：

- 显示尺寸需应用旋转：90°/270° 交换宽高；FFmpeg 默认 autorotate，拼图与转码时保持一致。
- 可变帧率：优先 `avg_frame_rate`，为 `0/0` 时退回 `r_frame_rate`；逐帧步进按名义帧率近似。
- 时长缺失（部分流式/损坏文件）时，通过 `format.duration` 或最后一帧 pts 估算；失败则禁用拼图并提示。
- HDR（`smpte2084`、`arib-std-b67`）与 alpha 单独标记，作为转码与提示依据。
- 动图识别：GIF/APNG/WebP，`kind=animated_image`，可获取尺寸、时长与平均帧率，但浏览器不暴露逐帧控制。

兼容性判定输出三态：`direct`、`remux`、`transcode`（对应播放模式的 `hls`），并附带原因（容器、视频编码、音频编码、HDR、alpha）。

### 6.6 Contact Sheet 采样

采样策略通过请求参数选择：

| 策略 | 说明 | 适用 |
| --- | --- | --- |
| `uniform`（默认） | 在 `[0, duration]` 内取 `count` 个近似等距时间点 | 通用浏览 |
| `interval` | 固定间隔（如每 2 秒）取帧 | 长视频、固定节奏素材 |
| `scene` | 用 `select='gt(scene,阈值)'` 检测场景切换后取帧 | 内容变化大的视频 |
| `keyframe` | 用 ffprobe 列出关键帧时间后取帧 | 快速、低成本采样 |

默认参数：`count=24`，范围 1–500；时间点取 `(i + 0.5) * duration / count`，避开首尾黑场；`interval` 模式从 0 开始且不超过 `duration - ε`。

**执行方式**

- 所有策略最终都按时间点并行 seek：每条命令 `-ss t -i file -frames:v 1`，并发上限由 `--extract-workers` 控制（默认 4）。
- `interval` 从 0 开始，按固定间隔生成时间点，不超过时长。
- `keyframe` 先用 ffprobe 列出关键帧时间，再均匀挑选最多 `count` 个。
- `scene` 需要完整解码：先用 `scale=320` 降采样，再用 `select='gt(scene,阈值)',showinfo` 检测，作为异步 job 执行并上报进度。
- 当前没有「单次解码 + fps 滤镜」的密集采样路径，属于后续优化项。

单个时间点抽帧的基准命令：

```bash
ffmpeg -hide_banner -v error -nostdin \
  -ss 12.345 -i input.mov \
  -map 0:v:0 -an -sn -dn \
  -vf "scale=192:-2:flags=lanczos" \
  -frames:v 1 -f image2pipe -c:v mjpeg -q:v 3 -
```

偶发空帧（seek 落在最后一帧之后）时向回退 1–2 帧重试一次。

### 6.7 拼图合成

**采用 Go 侧合成，而不是 FFmpeg `tile` 滤镜**，原因：

- 可精确控制网格、间距、背景色、分页（多张图）与元数据，不受滤镜布局限制。
- 输出使用标准库 `image/jpeg`，无需 CGO 的 WebP 编码器，`CGO_ENABLED=0` 可交叉编译。
- 可以与抽帧流水线结合：读取 FFmpeg 输出的 MJPEG 流，逐帧绘制，内存恒定。
- 时间码/帧号由前端叠加，服务端图片保持纯净，便于任意前端复用与导出。

**布局**

- 默认缩略图宽 192px，按显示宽高比计算高度（偶数对齐），列数默认 6，间距 8px，外边距 8px，背景 `#0f1115`。
- 页面宽度上限 8192px；宽度超出直接拒绝。高度超出时按行分页，生成多张 sheet，元数据记录每张的尺寸与 tile 坐标。
- 输出 JPEG（质量 88）；透明源在拼图中以背景色填充（透明信息在播放阶段单独处理）。

**元数据**

```json
{
  "assetId": "asset_3f2a...",
  "sourceId": "src_9c41...",
  "params": {
    "strategy": "uniform",
    "count": 24,
    "intervalSeconds": 2,
    "sceneThreshold": 0.3,
    "tileWidth": 192,
    "cols": 6,
    "gap": 8,
    "format": "jpeg",
    "quality": 88
  },
  "sheets": [
    {
      "assetId": "asset_3f2a..._0",
      "url": "/v1/assets/asset_3f2a..._0",
      "width": 1200,
      "height": 800,
      "cols": 6,
      "rows": 4,
      "tileWidth": 192,
      "tileHeight": 108
    }
  ],
  "tiles": [
    {"index": 0, "time": 0.25, "frame": 0, "sheet": 0, "x": 8, "y": 8, "w": 192, "h": 108}
  ]
}
```

- `frame` 为按名义帧率估算的帧号，VFR 下仅作展示参考。
- 顶层 `assetId` 为元数据资产，`sheets[].assetId` 为图片资产。
- 元数据与图片一起写入缓存，路径 `/v1/assets/{assetId}` 返回图片，`/v1/sheets/{assetId}` 返回元数据。

**缓存键**：`sha256(sourceFingerprint + 规范化参数 JSON)`。参数包含采样策略、数量、间隔、阈值、缩略图宽度、列数、间距、格式、质量；不包含展示层参数。

### 6.8 播放策略

| 条件 | 策略 | 实现 |
| --- | --- | --- |
| GIF / APNG / 动画 WebP | `native_image` | 前端 `<img>` 原生循环，不创建播放会话 |
| 容器与编码均被浏览器支持 | `direct` | `GET /v1/sources/{id}/stream`，Range + ETag |
| 编码兼容、容器不兼容（如 MKV/MOV 中的 H.264/AAC） | `remux` | `-c copy` 重封装为普通 MP4（`+faststart`），完成后提供静态文件 |
| 编码不兼容（ProRes、DNxHR、HEVC、10-bit、HDR、alpha） | `hls` | 实时转码为 H.264/AAC 的 fMP4 HLS |
| 转码失败或 FFmpeg 不可用 | `unsupported` | 返回原因与建议，仍展示 probe 与拼图 |

**决策输入**

- 后端 probe 结果。
- 前端在 `POST /v1/sources/{id}/playback` 中上报的能力（可选）：`{containers, videoCodecs, audioCodecs, maxWidth, maxHeight}`，codec 使用 RFC 6381 字符串（如 `avc1.640028`、`hvc1.1.6.L120.90`、`vp09.00.10.08`、`av01.0.08M.08`）。
- 前端通过 `MediaSource.isTypeSupported` 生成能力列表（不可用时使用默认能力集）；后端结合 probe 与上报能力决定策略。前端播放失败时自动以 `strategy=hls` 重试一次。

**直放**

- `/v1/sources/{id}/stream` 支持单段 Range、`ETag` 与 `Last-Modified`，ETag 基于源指纹。
- 当前契约将流响应固定为 `video/mp4`；非 MP4 直放依赖浏览器嗅探，按 probe MIME 返回属于后续项。
- 源文件变化时指纹与 ETag 变化，前端会重新探测。

**重封装**

```bash
ffmpeg -hide_banner -v error -nostdin -i input.mkv \
  -map 0:v:0 -map 0:a:0? -c copy \
  -movflags +faststart \
  output.mp4
```

- 重封装通常秒级完成，写入缓存后作为不可变资产提供；`+faststart` 把 moov 前置，保证 `<video>` 直放与拖动兼容。
- 重封装前检查音轨编码；不兼容时省略 `-map 0:a`，v1 选择静音并提示，后续可单独转码音轨。

**HLS 转码**

```bash
ffmpeg -hide_banner -v error -nostdin -i input.mov \
  -map 0:v:0 -map 0:a:0? \
  -vf "scale='min(1920,iw)':'min(1920,ih)':force_original_aspect_ratio=decrease:force_divisible_by=2:flags=lanczos,format=yuv420p" \
  -c:v libx264 -preset veryfast -crf 21 -profile:v high \
  -g 48 -keyint_min 48 -sc_threshold 0 \
  -c:a aac -b:a 160k -ac 2 \
  -f hls -hls_time 2 -hls_playlist_type event -hls_segment_type fmp4 \
  -hls_fmp4_init_filename init.mp4 \
  -hls_segment_filename 'seg_%05d.m4s' index.m3u8
```

- 编码器优先级：硬件（`h264_videotoolbox` / `h264_nvenc` / `h264_qsv` / `h264_amf`）→ `libx264`；启动时按 capabilities 选择，失败自动回退软件编码。硬件编码器使用 `-b:v` / `-cq` / `-q:v` 等码控参数，不使用 `-crf`，由转码器按编码器映射。
- 长边默认限制 1920（等比缩放，不放大），可配置；`-g` 当前固定为 48 帧（24fps 下约 2 秒一个关键帧），按目标帧率动态计算属于后续项。
- HLS 使用 event 类型，前端 `hls.js` 轮询播放列表，首个分片就绪即可起播；响应需设置正确的 MIME：`.m3u8` 为 `application/vnd.apple.mpegurl`，`.m4s` 为 `video/iso.segment`，init 为 `video/mp4`。
- 会话空闲 30 分钟或收到 `DELETE` 时终止 FFmpeg 并清理分片；服务启动时会清理上一次运行遗留的 `playback/` 目录。
- HDR 在 FFmpeg 支持 tonemap 时转 SDR；不支持时返回能力标志并在 UI 提示，转码结果的色彩可能不准确。alpha 在 H.264 下丢失，UI 明确提示，VP9/WebM alpha 转码属于后续项。

**动图**

- 播放使用 `<img>`，支持循环；暂停/逐帧不可用，UI 隐藏时间轴控制，展示「动图」标识。
- 重新播放通过重新挂载 `<img>` 实现。
- 逐帧浏览作为后续增强：Chromium 可用 `ImageDecoder`（WebCodecs），Safari 不支持时回退原生播放；也可选转成 WebM/VP9 以支持逐帧（会损失原始时序精度）。

### 6.9 任务系统

- 任务类型：OpenAPI 保留 `sheet`、`remux`、`hls`、`probe_full` 枚举，当前只提交 `sheet`。remux 在 `POST /v1/sources/{id}/playback` 中同步完成并写入媒体缓存；HLS 是长期播放会话，由 playback 服务管理生命周期。
- 队列使用固定 worker 池，并发为 `min(4, NumCPU)`；同一 Source 的同类任务通过 keyed lock 串行，不同 Source 可并行。
- 任务快照保留最近 200 个；进度统一为 `{phase, percent, processed, total}`。
- 进度：FFmpeg 使用 `-progress pipe:1 -nostats`，解析 `out_time_ms` 与 `frame`；拼图按已处理帧数计算。
- 取消：`DELETE /v1/jobs/{id}` 触发 context 取消，终止子进程、删除临时目录；SSE 发送 `job.cancelled`。
- 失败：job 保存 FFmpeg stderr 摘要；HLS 的完整 FFmpeg 日志写入 `playback/<sessionId>/ffmpeg.log`，API 不回传完整路径。
- 任务结果：成功后的 Asset 立即进入缓存；相同参数的后续请求直接命中，不再创建 job。
- 进程清理：启动时清理 `uploads/` 中超过 24 小时的残留与遗留的 `playback/` 目录；退出时取消全部任务。
- `probe_full`、独立的转码任务队列与转码并发配置属于后续项。

### 6.10 缓存与存储

```
<cacheRoot>/
├── sheets/<assetId>/meta.json       # 拼图元数据
├── sheets/<assetId>/0.jpg           # 第 1 页
├── sheets/<assetId>/1.jpg           # 第 2 页（分页时）
├── media/<assetId>/output.mp4       # 重封装产物
├── playback/<sessionId>/master.m3u8 # HLS 播放列表（会话期间）
├── playback/<sessionId>/seg_00000.m4s
├── playback/<sessionId>/ffmpeg.log
├── uploads/<uploadId>/<filename>    # 浏览器上传副本
└── tmp/                             # 原子写入的临时目录
```

- 内容寻址：assetId 由缓存键派生；写入采用「临时目录 → 原子 rename」，避免读到半成品。
- 当前没有 LRU 与缓存总量上限；通过 `csviewer cache clear` 手动清理，LRU/`--max-cache-gb` 属于后续项。
- 播放分片按会话 TTL 清理；上传副本在 Source 注销时删除，启动时也清理超过 24 小时的残留。
- token 默认每次启动随机生成，不落盘；当前不保存 `state.json` 或最近打开记录。
- 缓存目录默认使用系统应用缓存目录（Windows `%LOCALAPPDATA%`，macOS `~/Library/Caches`，Linux `$XDG_CACHE_HOME`），可通过 `--cache-dir` 覆盖。

### 6.11 本地安全模型

威胁模型：本机其他用户、浏览器中恶意网页对 localhost 的跨站请求、DNS rebinding、路径穿越。

| 措施 | 说明 |
| --- | --- |
| 回环绑定 | 默认 `127.0.0.1:8787`，不监听 `0.0.0.0`；需要局域网访问必须显式 `--host` 并配置 token |
| Host 校验 | 只接受 `localhost`、`127.0.0.1`、`[::1]` 及配置的主机名，防 DNS rebinding |
| 会话 Cookie | `GET /v1/session` 下发 12 小时有效、`HttpOnly; SameSite=Strict; Path=/v1` 的随机会话 Cookie |
| CSRF | 所有写操作要求 `X-CSRF-Token`（由 `/v1/session` 返回），与 Cookie 双提交校验 |
| 非浏览器客户端 | 支持 `Authorization: Bearer <启动时打印的 token>` |
| 路径白名单 | 默认允许用户主目录；`--allow-root` 追加；`EvalSymlinks` 后做大小写不敏感的前缀校验（Windows），拒绝越界与设备路径 |
| CORS | 不发送 CORS 响应头；`Origin` 只允许回环主机名（含 Vite 开发代理的 `localhost:5173`），其他跨源请求返回 `invalid_origin` |
| 请求体限制 | 上传流式写盘，默认上限 50 GiB，超限中断并清理；普通 JSON 请求体未单独设置 1 MB 上限 |
| 安全响应头 | 生产 UI 下发 CSP：`default-src 'self'; img-src 'self' data: blob:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; worker-src 'self' blob:; base-uri 'none'; object-src 'none'; frame-ancestors 'none'`，以及 `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy: no-referrer`；桌面模式仅追加 `connect-src ipc: http://ipc.localhost` |
| 不做的事 | 不提供目录浏览、不代理任意 URL、不执行上传文件名、不把路径拼进 shell 命令（使用 `exec.Command` 参数数组） |

> 媒体元素（`<video>`/`<img>`）无法附加自定义请求头，因此会话使用 Cookie；跨站请求因 `SameSite=Strict` 不会携带 Cookie，读响应又被 CORS 阻断。

### 6.12 错误与日志

- 错误统一为 RFC 7807 `application/problem+json`：

```json
{
  "type": "about:blank",
  "title": "Forbidden",
  "status": 403,
  "detail": "The path is outside the configured allowed roots.",
  "code": "path_not_allowed"
}
```

- 错误码（稳定，供前端分支）：`invalid_request`、`invalid_host`、`invalid_origin`、`unauthorized`、`csrf_failed`、`path_not_allowed`、`source_not_found`、`unsupported_media`、`ffmpeg_unavailable`、`job_not_found`、`request_cancelled`、`transcode_failed`、`playback_not_ready`、`playback_session_not_found`、`upload_too_large`、`not_found`、`internal_error`。
- 日志：`slog` JSON 写 stderr，字段包含 `request_id`、`source_id`、`job_id`、`duration_ms`；HLS 的 FFmpeg 日志写入 `playback/<sessionId>/ffmpeg.log`，API 不回传完整路径。
- 健康检查：`GET /healthz` 返回版本与 FFmpeg 可用性；不需要鉴权。

## 7. API 契约

### 7.1 设计原则

- **OpenAPI 3.1 契约先行**：`api/openapi.yaml` 手工维护，`oapi-codegen` 生成 Go 类型与 strict server 接口，`orval` 生成 TS 客户端与 TanStack Query hooks。
- **版本化**：URL 前缀 `/v1`；v1 内只做向后兼容的增量变更；破坏性变更发布 `/v2` 并保留过渡期。
- **能力发现**：`/v1/capabilities` 返回服务端支持的功能、编码器、限制；前端不硬编码假设。
- **幂等**：拼图请求命中缓存直接返回 200 + Asset；未命中返回 202 + Job。
- **错误一致**：所有非 2xx 使用 problem+json。
- **资源 ID 不可猜测**：带前缀的 128 位随机 ID，配合会话鉴权。

### 7.2 鉴权流程

1. 页面加载后调用 `GET /v1/session`（同源）。
2. 响应设置会话 Cookie，并返回 `{csrfToken, expiresAt, version}`。
3. 前端 API 客户端在写请求上附加 `X-CSRF-Token`。
4. 视频/图片等 GET 请求依赖 Cookie 自动携带。
5. 开发模式由 Vite 代理 `/v1`，后端允许 `http://localhost:5173` 作为 Origin；代理需设置 `changeOrigin: true`，让后端看到合法的 `Host`（`127.0.0.1:8787`）。

### 7.3 端点

| Method | Path | 说明 | 成功 |
| --- | --- | --- | --- |
| GET | `/healthz` | 存活与 FFmpeg 状态 | 200 |
| GET | `/v1/capabilities` | 版本、编码器、限制、功能开关 | 200 |
| GET | `/v1/session` | 建立会话、下发 Cookie 与 CSRF token | 200 |
| POST | `/v1/sources` | 注册本地路径 `{path}`，同步探测 | 201 |
| GET | `/v1/sources/{id}` | Source 详情与 probe | 200 |
| DELETE | `/v1/sources/{id}` | 注销 Source，删除上传副本 | 204 |
| POST | `/v1/uploads` | multipart 上传（兜底入口），流式落盘 | 201 |
| POST | `/v1/sources/{id}/sheets` | 请求 contact sheet；命中 200，未命中 202 + jobId | 200/202 |
| GET | `/v1/sheets/{assetId}` | 拼图元数据（tiles、sheets） | 200 |
| GET | `/v1/assets/{assetId}` | 不可变 JPEG 拼图资产，`ETag` + `Cache-Control: immutable` | 200 |
| GET | `/v1/sources/{id}/stream` | 原始媒体，支持 Range | 200/206 |
| POST | `/v1/sources/{id}/playback` | 创建播放会话 `{capabilities?, strategy?}` | 200 |
| GET | `/v1/playback/{sid}/master.m3u8` | HLS 播放列表 | 200 |
| GET | `/v1/playback/{sid}/{file}` | HLS init/分片，或 remux MP4，支持 Range | 200/206 |
| DELETE | `/v1/playback/{sid}` | 结束会话并清理 | 204 |
| GET | `/v1/jobs/{id}` | 任务状态与结果 | 200 |
| GET | `/v1/jobs/{id}/events` | SSE 进度流 | 200 |
| DELETE | `/v1/jobs/{id}` | 取消任务 | 202 |

**请求/响应要点**

- `POST /v1/sources`：`{path}`；返回 Source，含 `probe`、`fingerprint`、`suggestedPlayback`。
- `POST /v1/sources/{id}/sheets`：

```json
{
  "strategy": "uniform",
  "count": 24,
  "intervalSeconds": 2,
  "sceneThreshold": 0.3,
  "tileWidth": 192,
  "cols": 6,
  "gap": 8,
  "format": "jpeg",
  "quality": 88
}
```

- `POST /v1/sources/{id}/playback`：

```json
{
  "capabilities": {
    "containers": ["mp4", "webm"],
    "videoCodecs": ["avc1.640028", "vp09.00.10.08"],
    "audioCodecs": ["mp4a.40.2", "opus"],
    "maxWidth": 3840,
    "maxHeight": 2160
  }
}
```

响应：

```json
{
  "sessionId": "ps_9d2f...",
  "mode": "hls",
  "url": "/v1/playback/ps_9d2f.../master.m3u8",
  "mime": "application/vnd.apple.mpegurl",
  "reason": "video codec prores is not browser-safe"
}
```

- `mode` 枚举：`direct`、`remux`、`hls`、`native_image`、`unsupported`。
- `direct`/`remux` 返回可 `src` 的 URL；`hls` 返回播放列表 URL；`native_image` 返回源文件 URL 与尺寸。

### 7.4 Job 与 SSE

```json
{
  "id": "job_4b7c...",
  "type": "sheet",
  "sourceId": "src_9c41...",
  "state": "running",
  "progress": {"phase": "extract", "percent": 42, "processed": 10, "total": 24},
  "createdAt": "2026-12-13T10:00:00Z"
}
```

SSE 端点：

- `Content-Type: text/event-stream`；当前未显式设置 `Cache-Control` 与 `X-Accel-Buffering`，反向代理部署时需补充。
- 事件：`job.progress`、`job.completed`、`job.failed`、`job.cancelled`；每 15 秒发送注释心跳。
- 连接建立后先发送当前快照，避免前端错过早期进度；客户端断线按 `retry: 3000` 重连，并通过 `GET /v1/jobs/{id}` 对齐状态。

### 7.5 缓存与 HTTP 语义

| 资源 | 缓存头 | 说明 |
| --- | --- | --- |
| `/v1/assets/{id}` | `Cache-Control: private, max-age=31536000, immutable` | 内容寻址，永不变化；private 避免共享代理缓存 |
| `/v1/sources/{id}/stream` | `ETag` + `Last-Modified` + `Accept-Ranges: bytes` | 源文件可能变化，ETag 基于 size/mtime |
| `/v1/sheets/{id}` | 无显式缓存头 | 元数据不可变，依赖前端查询缓存 |
| `/v1/capabilities` | 无显式缓存头 | 启动后基本不变，允许浏览器按默认策略处理 |
| HLS 播放列表 | `no-cache`，分片 `immutable` | event 列表持续增长 |

### 7.6 契约治理

- CI 中运行 `oapi-codegen` 与 `orval` 生成代码，检查生成结果无未提交差异。
- Handler 实现生成的 strict server 接口，编译期保证参数与响应类型一致。
- 集成测试使用 `httptest` + 生成的客户端，覆盖成功、错误与取消路径。
- 任何端点变更必须先改 `openapi.yaml`，再生成代码；禁止手写与契约不一致的类型。

## 8. 前端架构

### 8.1 技术栈

React 19 + TypeScript + Vite；TanStack Query（服务端状态）、Zustand（播放器状态）、Tailwind CSS 4（样式）、hls.js（HLS 兜底）、lucide-react（图标）、fflate（多页导出 zip）。桌面模式通过 `@tauri-apps/plugin-dialog` 调用原生文件对话框。

### 8.2 目录结构

```
web/src/
├── app/                  # App.tsx：单页布局、Provider、错误与空状态
├── features/
│   ├── contact-sheet/    # HoverPreview、hover、export（单页 JPEG / 多页 zip）
│   └── player/           # PlaybackSurface、usePlayback、seek、hints、usePlayerHotkeys
├── lib/
│   ├── api/              # 生成的客户端 + fetch 包装（CSRF、错误映射）
│   ├── contact-sheet/    # 密度预设、DPR tileWidth、请求参数
│   ├── format/           # 时间码、帧号、错误格式化
│   ├── playback/         # 浏览器能力上报
│   └── desktop.ts        # Tauri 运行时检测与原生文件对话框
├── stores/               # playerStore
├── styles/
├── test/
└── main.tsx
```

### 8.3 状态分层

| 状态 | 归属 | 说明 |
| --- | --- | --- |
| capabilities、source、job | TanStack Query | 服务端数据，按 key 缓存与失效 |
| 当前时间、时长、播放状态 | Zustand | 高频更新，避免 Query 缓存抖动 |
| sheet、jobId、打开/导出错误 | React 本地状态 | 单页单文件场景，避免过度全局化 |
| URL 参数 | 暂不引入 | 单用户单文件场景，保持简单 |

Query keys 使用生成的路径键：`['/v1/capabilities']`、`['/v1/sources/{id}']`、`['/v1/jobs/{id}']`。拼图结果保存在 App 组件状态，完成或缓存命中后直接渲染；参数变化时按新参数请求。

### 8.4 播放器

- `usePlayback(source)`：调用 playback 接口，按 `mode` 选择 `<video src>` 或 `hls.js`；卸载时销毁实例。
- 能力上报：初始化时通过 `MediaSource.isTypeSupported` 生成能力列表；播放出错自动以转码模式重试一次，并提示原因。
- 控制：播放/暂停、时间轴、全屏、逐帧前后、时间码与帧号显示；音量、倍速、循环属于后续项。
- 逐帧：`currentTime = clamp(t ± 1/fps)`；VFR 下标注「近似」。
- 缓冲与错误：监听媒体 `error` 与 hls.js 致命错误，显示可操作错误；播放失败自动以 HLS 重试一次。
- 动图：`<img>` 循环展示，隐藏不适用的控制，重新挂载即可重播。

### 8.5 Contact Sheet 网格

- 每个 sheet 页只加载一张图片，Tile 以绝对定位的透明按钮叠在图片上，避免为每格发请求。
- `tileWidth` 按 `devicePixelRatio` 请求（1x/2x，封顶 2），保证高分屏清晰；该值参与缓存键，切换屏幕时按需重新生成。
- 网格按页面宽高比自适应容器，不引入虚拟滚动；当前上限 500 格，超大网格的虚拟化属于后续项。
- 每个格子叠加时间码（等宽字体），当前播放位置所在格子高亮；点击 seek，悬停显示放大预览与时间。
- 悬停预览复用当前页图片与 tile 坐标，不额外请求高分辨率缩略图。
- 密度控制：数量预设（12/24/48/96）与列数输入（2–12）；参数变化触发新的 sheet 请求（缓存命中则即时切换）。
- 加载策略：打开 Source 时请求 `count=12` 的首屏拼图；用户选择更高密度时按新参数请求。Job 进度以骨架格 + 进度条呈现。
- 导出：单页直接下载 JPEG，多页用 fflate 打包为 zip；前端即可完成，无需新端点。

### 8.6 布局与响应式

```
┌──────────────────────────────────────────────────────┐
│ 顶栏：打开文件 · 文件名/格式徽标 · 设置              │
├───────────────────────────┬──────────────────────────┤
│ 播放器（视频/动图）       │ Contact Sheet            │
│ 时间轴 + 传输控制         │ 工具栏（数量/列数/导出）  │
│                           │ 缩略图网格               │
└───────────────────────────┴──────────────────────────┘
```

- 宽屏左右分栏，窄屏上下堆叠；播放器保持 16:9 最大高度约束。
- 键盘快捷键：

| 按键 | 行为 |
| --- | --- |
| Space | 播放/暂停 |
| ← / → | 逐帧后退/前进 |
| Shift + ← / → | 后退/前进 1 秒 |
| J / K / L | 后退 1 秒 / 暂停 / 前进 1 秒 |
| Home / End | 跳到开头/结尾 |
| G | 聚焦 contact sheet |
| F | 全屏 |
| + / - | 增加/减少拼图密度 |

- 可访问性：所有图标按钮带 `aria-label`，焦点可见，时间码使用 `aria-live="off"` 避免刷屏；网格按钮可 Tab 聚焦，Enter/Space 触发跳转。

### 8.7 错误与空状态

- 未打开文件：展示拖拽区与「输入本地路径」入口，说明支持格式与本地模式限制。
- 路径不在白名单：错误横幅说明允许根目录，并提示通过 `--allow-root` 或 `config.toml` 调整。
- FFmpeg 缺失：能力面板显示不可用，拼图/转码返回 `ffmpeg_unavailable`，保留已注册 Source 与直放能力。
- 播放不兼容：展示原因；播放失败时前端自动以 HLS 重试一次。
- 任务失败：显示错误摘要；完整日志保留在缓存目录供排查。

## 9. 关键时序

### 9.1 打开文件到首屏拼图

```
UI                      API                 Core                    FFmpeg
 │ POST /sources {path}  │                    │                       │
 │──────────────────────►│ 校验路径/指纹       │                       │
 │                       │───────────────────►│ ffprobe               │
 │                       │                    │──────────────────────►│
 │                       │                    │◄────── JSON ──────────│
 │◄── 201 Source ────────│◄───────────────────│                       │
 │ POST /sheets (12)     │                    │                       │
 │──────────────────────►│ 命中缓存? ──否──► 创建 job                │
 │◄── 202 {jobId} ───────│                    │ 并行抽帧/合成          │
 │ GET /jobs/{id}/events │                    │──────────────────────►│
 │◄── progress... ───────│◄───────────────────│                       │
 │◄── completed {asset} ─│◄───────────────────│                       │
 │ 渲染网格；按需调密度   │                    │                       │
```

### 9.2 播放决策

```
UI                                  API                    Core
 │ POST /sources/{id}/playback      │                       │
 │ {capabilities}                   │                       │
 │─────────────────────────────────►│ 读取 probe             │
 │                                  │ 判定 direct/remux/hls  │
 │                                  │ 创建会话（必要时起转码）│
 │◄── {mode, url} ──────────────────│                       │
 │ mode=hls → hls.js 加载 master.m3u8                       │
 │ mode=direct → <video src=stream>                         │
```

### 9.3 点击格子跳转

```
Tile onClick(time) → player.seek(time) → video.currentTime = time
                   → 高亮该格子 → 时间轴同步 → 必要时等待缓冲
```

## 10. 可移植性与多前端策略

### 10.1 分层复用

| 层 | 复用方式 |
| --- | --- |
| HTTP API | 所有前端（Web、Tauri、CLI、移动）统一使用 `/v1` |
| Go core 包 | CLI 已直接复用；未来同进程客户端也可跳过 HTTP |
| OpenAPI | 生成各语言客户端；契约测试保证兼容 |
| 缓存与资产 | 多前端共享同一缓存目录与不可变 URL |

### 10.2 本地 Sidecar 模式

Tauri 桌面壳（M3 已实现）的接入方式：

1. Tauri 启动时 spawn `csviewer serve --port 0 --open=false`，并继承 `CSVIEWER_DESKTOP=1`。
2. Go 进程 stdout 输出 `{port, token, version}` 握手 JSON，Tauri 读取端口与 token；日志统一写 stderr，避免污染握手输出。
3. 前端通过本地 HTTP 访问；Tauri 负责进程生命周期、单实例锁、原生文件选择器。
4. 原生选择器拿到路径后调用 `POST /v1/sources`，避免大文件上传/复制。
5. 关闭窗口时由 Tauri 终止 sidecar 进程树；后端的退出钩子取消任务并清理临时目录。
6. 第二次启动由 `tauri-plugin-single-instance` 聚焦已有窗口，不启动第二个 sidecar。

### 10.3 CLI

`csviewer probe <file>`、`csviewer sheet <file> --count 24 --out sheet.jpg`、`csviewer cache clear` 复用 core 包，不启动 HTTP，便于脚本化与端到端测试，也验证 core 与 HTTP 解耦。`sheet` 支持四种采样策略、分页输出与自定义缓存目录；`cache clear` 清理拼图、remux、HLS、上传副本与临时目录。

### 10.4 服务端化预留

虽然 v1 是本地单用户，但以下接口已为服务端模式留出空间：

- Source 注册同时支持路径与上传。
- 缓存读写集中在 `cache.Store`，未来可替换为对象存储实现。
- 任务队列可替换为持久化队列；鉴权可替换为账号体系。
- 不在 v1 引入多租户字段，避免过度设计。

### 10.5 兼容策略

- API 主版本隔离；v1 内新增字段必须可选，前端忽略未知字段。
- 能力发现优先于版本判断：新功能通过 `/v1/capabilities` 的 feature 列表暴露，旧前端不受影响。
- 桌面壳与 Web 共用同一构建产物；差异只在打开文件方式与生命周期管理。

## 11. 性能目标

| 指标 | 目标 | 测量条件 |
| --- | --- | --- |
| 探测耗时 | < 300ms | 本地 4K MP4，头部完整 |
| 首屏拼图（12 格） | < 2s | 1080p、1 分钟、SSD |
| 首屏拼图（12 格） | < 3s | 4K、10 分钟、SSD |
| 完整拼图（48 格） | < 6s | 1080p、10 分钟 |
| 缓存命中 TTFB | < 150ms | 本地缓存 |
| 直放起播 | < 300ms | 浏览器已缓存 |
| 转码起播 | < 2.5s | 1080p、软件 x264 veryfast |
| 网格滚动 | 60fps | 500 格、可视约 24 格 |
| 后端常驻内存 | < 300MB | 空闲 + 单任务 |
| 空闲 CPU | ≈ 0% | 无播放/无任务 |

以上为设计目标，当前尚未建立自动化性能回归基线；发布前以 `task smoke` 与 `task e2e` 验证功能，性能数据需手工测量。

容量假设：

- 路径模式支持大文件；上传默认上限 50GB。
- 拼图最多 500 格，页面宽度上限 8192px，高度超出按行分页。
- 缓存不做总量限制，依赖手动清理；job worker 并发为 `min(4, NumCPU)`。

## 12. 构建、分发与运行

### 12.1 构建流水线

```bash
# 1. 生成 API 代码
task gen          # oapi-codegen + orval

# 2. 构建前端并同步 embed 目录
task web:build
task sync:ui

# 3. 构建纯 Go 单二进制
task build        # CGO_ENABLED=0，注入 VERSION

# 4. 完整验证
task ci           # gen + lint + test + build + smoke + e2e
```

- `Taskfile.yml` 提供 `dev`、`gen`、`fmt`、`lint`、`test`、`build`、`smoke`、`e2e`、`desktop:*`、`bump-version`、`version:check`、`ci` 任务，Windows/macOS/Linux 通用。
- 开发模式：Go 监听 8787，Vite 监听 5173 并代理 `/v1`；生产模式：单进程同时提供 UI 与 API。
- 版本注入：`-ldflags "-X main.version=..."`，`/healthz` 与 `/v1/capabilities` 返回版本号。

### 12.2 跨平台矩阵

| 目标 | 产物 | 备注 |
| --- | --- | --- |
| windows/amd64 | CLI zip + 桌面 NSIS 安装包 | CLI 为纯 Go 二进制；桌面包含 sidecar 与系统 WebView 依赖 |
| windows/arm64 | CLI zip | 交叉编译产物；桌面壳暂只发布 amd64 |
| darwin/amd64, darwin/arm64 | CLI tarball | 尚未制作 .app 与公证 |
| linux/amd64, linux/arm64 | CLI tarball | 未提供 Docker 镜像 |

发布包不携带 FFmpeg；用户自行安装，或通过 `--ffmpeg`/`FFMPEG_PATH`、`--ffprobe`/`FFPROBE_PATH` 指定。

### 12.3 FFmpeg 依赖与许可

- 发现顺序：`--ffmpeg` / `FFMPEG_PATH` → 可执行文件旁 `bin/` → `PATH`；未显式指定 ffprobe 时，还会尝试 ffmpeg 同目录的 `ffprobe`。
- 当前发布包不携带 FFmpeg，要求用户自备；`/v1/capabilities` 暴露实际版本与编码器。若未来随包分发 FFmpeg，需要重新评估体积、许可证与更新策略。
- **许可证注意**：FFmpeg 默认 LGPL，但启用 libx264/libx265 等组件会转为 GPL。分发前必须确认所选构建的许可证与编码器组合：
  - 优先使用 LGPL 构建，并依赖硬件编码器或可用的开源编码器；
  - 若分发 GPL 构建，需满足 GPL 的源码提供等义务；
  - 或让用户自行安装/指定 FFmpeg，程序只负责发现。
- 发行包若包含 FFmpeg，需附 `THIRD_PARTY_NOTICES`，列出 FFmpeg 版本、配置参数与许可证。

### 12.4 运行形态

- **便携版**：解压即用，运行 `csviewer serve --open` 自动打开浏览器；配置与缓存在用户目录。
- **桌面壳（已实现）**：Tauri 打包二进制与系统 WebView（Windows WebView2 / macOS WKWebView / Linux WebKitGTK），原生文件对话框，单实例；当前只发布 Windows NSIS 安装包。自动更新属后续项。
- **Docker（后续）**：多阶段构建，基础镜像安装 FFmpeg，用于 NAS/服务端模式；需要显式配置监听地址与 token。
- 单实例：桌面壳通过 `tauri-plugin-single-instance` 保证；CLI server 目前允许多实例，缓存目录锁属于后续项。
- 卸载/清理：提供 `csviewer cache clear` 与文档说明缓存目录位置。

## 13. 测试与质量

### 13.1 测试分层

| 层 | 工具 | 覆盖 |
| --- | --- | --- |
| Go 单元测试 | `testing` | 路径校验、指纹、采样时间计算、布局分页、缓存键、codec 映射、错误模型 |
| 媒体集成测试 | `testing` + FFmpeg | 用脚本生成的小样本验证 probe、抽帧、拼图尺寸/数量、转码输出可解析 |
| API 契约测试 | `httptest` + 生成的类型 | 端点状态码、problem+json、SSE 事件顺序、取消 |
| 前端单元 | Vitest + Testing Library | 时间码格式化、网格切片、播放器状态、键盘快捷键 |
| 端到端 | Playwright | 打开 fixture → 播放 → 点击格子 seek → 调整密度 → 转码播放 |
| 跨平台 CI | GitHub Actions | ubuntu 运行 `task ci`；桌面 Rust 测试、构建与自检在 Windows 执行 |

### 13.2 测试夹具

测试夹具在运行时用 FFmpeg 生成到 Playwright 的 `outputPath` 或 Go 测试临时目录，不提交二进制样本：

- 2 秒 H.264/AAC MP4（`testsrc2` + `sine`）
- 2 秒 ProRes 422 MOV（验证转码）
- 1 秒 VP9/WebM（验证直放）
- 1 秒 GIF（验证动图）
- 分段 MP4（验证采样与 seek）
- 静态画面与损坏/截断文件（验证错误路径）

测试通过 `-short` 跳过耗时的转码用例；CI 安装 FFmpeg 的版本允许差异，断言聚焦结构与可播放性，不比对像素。

### 13.3 质量门槛

- `go vet`、`golangci-lint` 无错误。
- 前端 `tsc --noEmit`、ESLint、Prettier 检查通过。
- `task gen` 后 `git diff --exit-code` 通过，保证契约生成结果与提交一致。
- 关键路径集成测试、`task smoke` 与 `task e2e` 必须通过。
- 性能回归基线尚未建立，属后续项。

## 14. 配置

优先级：CLI flag > 环境变量（前缀 `CSVIEWER_`）> 配置文件 > 默认值。配置文件通过 `--config` / `CSVIEWER_CONFIG` 指定；未指定时若当前目录存在 `config.toml` 则加载，TOML 格式。

| 配置 | Flag | 环境变量 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| 监听地址 | `--host` | `CSVIEWER_HOST` | `127.0.0.1` | 非回环需显式配置并设置 token |
| 端口 | `--port` | `CSVIEWER_PORT` | `8787` | `0` 表示自动分配 |
| 自动打开浏览器 | `--open` | `CSVIEWER_OPEN` | `false` | 桌面壳固定传 `false` |
| 缓存目录 | `--cache-dir` | `CSVIEWER_CACHE_DIR` | 系统缓存目录下的 `contact-sheet-viewer` | 见 §6.10 |
| 允许根目录 | `--allow-root`（可重复） | `CSVIEWER_ALLOW_ROOTS`（路径分隔符） | 用户主目录 | 路径白名单 |
| FFmpeg | `--ffmpeg` | `FFMPEG_PATH` | 自动发现 | 绝对路径 |
| ffprobe | `--ffprobe` | `FFPROBE_PATH` | 自动发现 | 绝对路径 |
| 最大拼图格数 | `--max-tiles` | `CSVIEWER_MAX_TILES` | `500` | 请求超过则返回 400 |
| 抽帧并发 | `--extract-workers` | `CSVIEWER_EXTRACT_WORKERS` | `4` | 逐时间点 seek 并发 |
| 转码长边上限 | `--max-transcode-long-side` | `CSVIEWER_MAX_TRANSCODE_LONG_SIDE` | `1920` | 控制 CPU 与带宽 |
| 上传上限 | `--max-upload-gb` | `CSVIEWER_MAX_UPLOAD_GB` | `50` | 流式写入，超限中断 |
| 会话 token | `--token` | `CSVIEWER_TOKEN` | 随机生成 | 供非浏览器客户端使用 |
| 日志级别 | `--log-level` | `CSVIEWER_LOG_LEVEL` | `info` | `debug/info/warn/error` |
| 桌面模式 | — | `CSVIEWER_DESKTOP` | `false` | 桌面壳设置；仅追加 CSP 的 Tauri IPC 源 |
| 配置文件 | `--config` | `CSVIEWER_CONFIG` | 当前目录 `config.toml`（存在时） | TOML |

`--max-cache-gb`、`--log-file`、`--transcode-workers`、`--dev-origin` 尚未实现，见 §16.1。

## 15. 风险与应对

| 风险 | 影响 | 应对 |
| --- | --- | --- |
| 浏览器编解码能力差异 | 同一文件在 Chrome/Safari 表现不同 | 能力上报 + 播放失败自动转码；E2E 覆盖 Chromium，Safari/Firefox 手工验证 |
| 硬件编码器不可用或质量差异 | 转码失败/花屏 | 启动探测 + 失败回退 libx264；按编码器选择参数 |
| FFmpeg 许可证 | 分发合规风险 | 当前要求用户自备；若随包分发，明确构建许可、优先 LGPL/硬件编码并附 notices |
| 超大文件与上传 | 复制耗时、磁盘占用 | 路径模式为主；上传流式落盘；桌面壳已使用原生选择器 |
| 长视频拼图耗时 | 首屏慢 | 首屏低密度 + 并行 seek + 缓存 + 进度；场景检测降采样 |
| 可变帧率/旋转/HDR | 时间码与显示尺寸不准 | probe 归一化；UI 标注「近似」；HDR tonemap 或提示 |
| 动图无法逐帧 | 功能受限 | 原生播放优先；WebCodecs ImageDecoder 增强属后续项 |
| Windows 长路径与中文路径 | 打开/缓存失败 | UTF-8 与路径规范化；`\\?\` 前缀尚未实现，属后续项 |
| 端口冲突/多实例 | 启动失败/缓存竞争 | `--port 0`、桌面壳单实例、明确错误提示；服务端缓存目录锁属后续项 |
| 本地 HTTP 被恶意网页利用 | 任意文件读取 | 回环绑定、Host/Origin 校验、Cookie + CSRF、路径白名单 |
| 缓存膨胀 | 磁盘占满 | 当前依赖手动 `cache clear`；LRU 与上限属后续项 |
| FFmpeg 子进程泄漏 | 资源占用 | context 取消、进程组终止、启动清理遗留 `playback/` 与过期上传、退出回收 |

## 16. 里程碑

| 阶段 | 范围 | 退出标准 | 状态 |
| --- | --- | --- | --- |
| M0 骨架 | Go 服务、config、probe、Source 注册、直放、uniform 拼图、React 播放器与网格、缓存 | 打开 MP4 可播放，2s 内看到 12 格拼图，点击可 seek | 已完成 |
| M1 可用 | remux/HLS 转码、job/SSE/取消、动图、安全加固、错误态、能力协商 | ProRes/MKV 可转码播放；任务有进度可取消；安全测试通过 | 已完成 |
| M2 完善 | 场景/关键帧采样、密度控制、悬停预览、逐帧、导出、HDR/alpha 提示 | 审片场景完整；长视频操作流畅；E2E 覆盖 | 已完成 |
| M3 扩展 | Tauri 桌面壳、原生文件对话框、单实例、CLI；同一 API 接入第二个前端 | 桌面版可分发；CLI 可脚本化 | 已完成（v1.0.0） |
| M4 后续 | 自动更新、LRU/缓存上限、`state.json`、网格虚拟化、Docker/服务端模式、WebCodecs 动图逐帧 | 按单项需求定义 | 未开始 |

### 16.1 已知偏差与后续项

| 项目 | 当前实现 | 后续 |
| --- | --- | --- |
| 缓存 LRU 与总量上限 | 仅 `csviewer cache clear` 手动清理 | 实现 `--max-cache-gb` 与 LRU |
| `state.json` / 最近打开 | 不持久化任何客户端偏好 | 保存最近打开与窗口偏好 |
| 网格虚拟化 | 全量 DOM + 绝对定位按钮，500 格以内可用 | 引入虚拟滚动，支持更大密度 |
| Tauri 自动更新 | 未实现 | 接入 Tauri updater 与签名 |
| Docker / 服务端模式 | 未提供 | 多阶段镜像、显式监听与鉴权 |
| 动图逐帧 | `<img>` 原生循环 | WebCodecs `ImageDecoder` 增强 |
| 完整哈希 / `probe_full` | 仅按头尾 1 MiB + size/mtime 指纹 | 后台全量哈希与帧数统计 |
| 独立转码任务队列 | remux 同步完成，HLS 为会话 | `--transcode-workers` 与进度化转码任务 |
| HLS 关键帧间隔 | 固定 `-g 48` | 按目标帧率动态计算 |
| CLI/服务端单实例锁 | 仅桌面壳单实例 | 缓存目录锁与 `--allow-multiple` |
| JSON 请求体 1 MB 上限 | 未实现 | 统一请求体限制中间件 |
| 性能回归基线 | 未建立 | 记录首屏拼图与缓存命中耗时并告警 |
| 单次解码密集采样 | 所有策略按时间点并行 seek | 高密度短片走单次解码 + fps 滤镜 |
| 播放器音量/倍速/循环 | 未实现 | 按需补充传输控制 |
| 直放 Content-Type | 固定 `video/mp4` | 按 probe format/MIME 返回 |

## 17. 附录

### 17.1 术语

| 术语 | 含义 |
| --- | --- |
| Contact sheet | 按时间/场景抽取多帧后排列成的缩略图网格 |
| Tile | contact sheet 中的单个缩略图格 |
| Sprite sheet | 所有缩略图拼成的一张图片，前端按坐标切片 |
| Source | 被打开的媒体文件及其探测信息 |
| Asset | 后端生成并缓存的不可变产物 |
| Job | 异步任务，含进度与取消 |
| Sidecar | 由桌面壳以子进程方式启动的本地后端 |
| 直放 / 重封装 / 转码 | 原文件直接播放 / 换容器不重编码 / 重新编码 |
| fMP4 | fragmented MP4，适合流式播放与 MSE |
| HLS | HTTP Live Streaming，分片播放列表协议 |

### 17.2 决策记录（ADR 摘要）

| # | 决策 | 备选 | 结论与理由 |
| --- | --- | --- | --- |
| 1 | 前后端通过 HTTP/JSON 分离 | 进程内绑定、gRPC | 支持多前端与独立调试；REST + SSE 足够 |
| 2 | 后端使用 Go | Python、Rust、Node | 单二进制、纯 Go 交叉编译、并发任务模型 |
| 3 | OpenAPI 契约先行 | code-first、gRPC | 多语言 SDK 与契约测试，前后端解耦 |
| 4 | FFmpeg 外置 CLI | libav CGO、GStreamer、WASM | 格式覆盖、硬件编码、可替换、无 CGO |
| 5 | 原生直放优先，转码兜底 | 全部转码、仅原生 | 本地播放零延迟，兼容性有退路 |
| 6 | Go 侧合成拼图 | FFmpeg tile 滤镜 | 布局/分页/元数据可控，纯 Go JPEG 输出 |
| 7 | 前端叠加时间码 | 服务端烧字 | 无字体依赖、可缩放、多前端复用 |
| 8 | React + Vite | Vue、Svelte、Next.js | 播放器/组件生态成熟，SPA 易 embed |
| 9 | 不引入数据库 | SQLite、bbolt | 单机规模足够；保留未来引入纯 Go 存储的空间 |
| 10 | 本地路径为主、上传兜底 | 仅上传、仅路径 | 避免大文件复制，同时照顾浏览器拖拽体验 |
| 11 | Cookie 会话 + CSRF | URL token、无鉴权 | 媒体元素可用，防跨站与 DNS rebinding |
| 12 | 缓存内容寻址 + JSON | 数据库索引、对象存储 | 实现简单、可并发、多前端复用 |
| 13 | Tauri v2 桌面壳 + sidecar | Electron、Wails | 复用系统 WebView；同源 HTTP、原生对话框与单实例 |
| 14 | 当前不引入网格虚拟化与组件库 | TanStack Virtual + shadcn/ui | 500 格以内全量 DOM 足够，减少依赖；大规模网格后续再引入 |
| 15 | CLI 直接复用 Go core 包 | CLI 作为 HTTP 客户端 | 无网络依赖、便于脚本化与端到端测试 |

### 17.3 参考资料

- FFmpeg Filters Documentation（`fps`、`scale`、`select`、`tile`、`metadata`）
- FFmpeg HLS Muxer 与 `-progress` 文档
- OpenAPI Specification 3.1
- oapi-codegen、orval、TanStack Query、hls.js 官方文档
- RFC 7807（Problem Details）、RFC 6381（Codec MIME 参数）
- Media Source Extensions、WebCodecs `ImageDecoder`
- Tauri Sidecar 文档
- FFmpeg License and Legal Considerations
