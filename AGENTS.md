# AGENTS.md

本文件面向在此仓库工作的编码代理。开始任何改动前，先阅读 `docs/ARCHITECTURE.md` 与 `README.md`。

## 项目定位

Contact Sheet Viewer 的可运行前后端应用，当前完成 M1「可用」并支持浏览器拖拽/文件选择上传。已实现 health / capabilities / session、Source 路径注册与 ffprobe 探测、multipart 上传与流式落盘、原始媒体直放、uniform contact sheet、内容寻址缓存、异步 jobs/SSE/取消、remux/HLS 转码、动图原生播放、能力协商、React 播放器与拼图网格。场景/关键帧采样、密度/悬停/逐帧/导出、Tauri/CLI/Docker 属于后续里程碑。

- 架构与边界：`docs/ARCHITECTURE.md`
- 安装、配置与命令：`README.md`
- 技术栈与版本：`README.md` 的「技术栈」表

## 环境

- Windows 开发环境使用 Git Bash；Taskfile 的任务显式指定 `sh: bash`。
- 依赖安装优先使用 Scoop（见全局 `AGENTS.md`）：

```bash
scoop install go task golangci-lint pnpm
```

- 基线工具链：Go 1.27+、Task 3.55+、golangci-lint 2.16+、pnpm 12+、Node 26+、FFmpeg/ffprobe（外置；探测与拼图需要）。
- 网络受限时 Go 模块可使用 `GOPROXY=https://goproxy.cn,direct`；Playwright 浏览器可使用 `PLAYWRIGHT_DOWNLOAD_HOST=https://npmmirror.com/mirrors/playwright`。这类环境配置不要写入仓库。
- `web/pnpm-workspace.yaml` 的 `allowBuilds.esbuild` 是 pnpm 12 安装前端依赖所必需的，不要删除。
- `web/package.json` 的 TypeScript 固定在 5.9.x，以匹配当前 `typescript-eslint` 的 peer 范围；升级前先验证 lint。

## 目录

```text
api/                  OpenAPI 契约与 oapi-codegen 配置
cmd/csviewer/         进程入口（serve / version / help）
internal/api/         路由、中间件、strict handler
internal/api/gen/     生成的 Go API 代码（禁止手改）
internal/cache/       内容寻址拼图与 remux 媒体缓存
internal/config/      flag > env > TOML > 默认值
internal/jobs/        任务队列、worker、进度、取消与 SSE 事件
internal/media/       ffprobe 调用、探测模型与播放建议
internal/platform/    FFmpeg/编码器发现、打开浏览器
internal/playback/    播放决策、remux、HLS 会话与清理
internal/session/     内存会话与 CSRF
internal/sheet/       uniform 采样、抽帧、JPEG 拼图与分页
internal/sources/     路径校验、指纹、LRU Source 注册表
internal/uploads/     浏览器上传流式落盘、文件名清洗与清理
internal/webui/       go:embed 前端产物与 SPA fallback
web/                  React 应用、Orval 配置、Playwright
scripts/smoke.sh      二进制 HTTP/UI 冒烟
```

## 常用命令

| 命令 | 用途 |
| --- | --- |
| `task dev` | 并行启动 Go 后端（8787）与 Vite（5173） |
| `task gen` | 从 OpenAPI 生成 Go strict server 与 TS 客户端 |
| `task fmt` | gofmt + Prettier |
| `task lint` | gofmt 检查、go vet、golangci-lint、ESLint、Prettier、tsc |
| `task test` | Go 单测 + Vitest |
| `task build` | 构建前端、同步 embed 目录、编译 `dist/csviewer(.exe)` |
| `task smoke` | 启动二进制并校验 health / session / capabilities / 内嵌 UI |
| `task e2e` | Playwright 打开本地 MP4，断言拼图、播放与点击 seek |
| `task ci` | gen + lint + test + build + smoke + e2e |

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
- 页面不得产生 console error；Playwright 冒烟会检查。

### 测试与质量

- 行为变化必须补测试：后端优先 Go `httptest`，前端优先 Vitest + Testing Library，跨层流程加 Playwright。
- 不得删除测试、跳过检查或降低阈值来让命令通过。
- 提交前运行 `task ci`；CI 在 Linux 上执行同一组命令。
- 格式化以 `task fmt` 为准；Go 使用 gofmt，前端使用 Prettier。

### 范围

- 未经明确要求，不要实现场景/关键帧采样、密度/悬停/逐帧/导出、Tauri、CLI 或 Docker；这些属于后续里程碑。路径注册、上传、探测、直放、uniform 拼图、jobs/SSE/取消、remux/HLS 与动图已经实现。
- 拼图是异步任务：命中缓存返回 200 + Sheet；未命中提交 job 并返回 202，前端通过轮询或 SSE 获取进度与结果。同类同 Source 任务由 jobs 队列串行执行。
- 本地文件访问必须经过 `internal/sources` 的允许根目录校验；不要新增绕过白名单的文件读取路径。只有服务端自写的上传副本（`internal/uploads`）可以通过 `RegisterStored` 跳过白名单。
- 不要修改 `docs/ARCHITECTURE.md` 作为实现取巧手段；架构变化先讨论并单独更新文档。
- 不要提交 `dist/`、`web/dist/`、`internal/webui/dist/` 的构建产物、`node_modules/`、`.tmp/`、Playwright 报告或本地 `config.toml`。
- 不要修改全局 Git 配置，不要 push 远程，除非用户明确要求。
