# AGENTS.md — Nook

## 1. 第一条红线：极致快的加载速度（Non-Negotiable）

无论做任何改动，**必须保证 Nook 拥有极致快的加载速度和流畅的交互体验**。任何会拖慢首屏（TTFB / FCP / LCP / TTI）或增加闲置资源占用的改动都不得合入：

- **零首屏 API 瀑布流**：保留服务端 HTML 内联注入（`window.__BOOTSTRAP__` + `window.__TELEMETRY__` 含 `generated_at_ms`）；内联数据新鲜时（≤ 4.5s）不得在挂载阶段再发一次阻塞/冗余的 `/api/telemetry` 请求。
- **极致轻量产物**：保持 `preact/compat` 别名、图标按需引入、非首屏面板（`SettingsPopover`、`DockerDrawer`）`React.lazy` 懒加载；关键路径**禁止**引入外部 Web 字体、大型 UI 库或第三方 CDN。
- **静态资源零 CPU 缓存**：保留 `embed.go` 嵌入资源的预压缩 gzip + `ETag` / `304 Not Modified` 机制，以及 `/assets/*` 一年 `immutable` 缓存；`index.html` 响应必须复用 `gzipPool` 并在锁外压缩。
- **克制 GPU 与渲染开销**：`backdrop-filter` **仅限 `scenic` 主题**启用，禁止加到基础 `.glass-surface` / `.search-bar` / 非玻璃主题（7/8 主题保持零背景模糊合成层）；移动端 `scenic` 模糊半径不超过 `14px`。
- **防止周期性全树重渲染**：4 秒遥测轮询必须按 `hostStats` / `dockerSnap` / `komariSnap` 切片独立更新并做签名对比；主列表与工具栏组件（`ServiceGrid`、`BookmarksDock`、`SearchBar`、`SettingsPopover`）保持 `memo()` + `useCallback`。
- **资源加载优先级**：`scenic` 壁纸在 `frontend/index.html` `<head>` 内 `preload`；不要给大量服务图标设置 `fetchPriority="high"`（避免局域网 HTTP/1.1 的 6 并发连接被抢占），仅前排可见图标使用 `loading="eager"`，其余保持 `lazy` + `decoding="async"`。

---

## 2. 项目结构与常用命令

- **技术栈**：Go 1.24（`embed.go` 打包 `frontend/dist` 为单文件二进制） + Vite 6 + TypeScript + Preact（`preact/compat`） + `lucide-react`。
- **常用命令**（在 `/Users/liangzai/Documents/project/nook` 下运行）：
  - 本地运行：`make dev`（或 `PORT=8080 CONFIG_DIR=./config ./nook`）
  - 前端热更新：`npm --prefix frontend run dev`（`/api`、`/icons`、`/custom-wallpapers` 已代理到 `127.0.0.1:8080`）
  - 完整构建：`make build`（执行 `tsc -b && vite build` 并编译 Go 二进制 `nook`）
  - 静态检查与后端竞态测试：`go vet ./... && go test -race -v ./...`
  - 前端单元测试：`npm --prefix frontend run test`

---

## 3. 前端与 UI 约定

- **8 套独立主题**：`paper`、`industrial`、`sidebar`、`code`、`desk`、`scenic`（浅/深玻璃）、`brutal`、`velvet`。改动共享样式时至少核对浅色、深色、`scenic` 与 `brutal` 主题。
- **搜索框与卡片分离**：禁止在 `.search-bar` 上挂 `.glass-surface`；吸顶 `.search-row.is-stuck` 必须与非吸顶状态保持相同纵向 padding（零 CLS），且页面顶部保持透明无硬横带；选中任意搜索结果后清空并失焦输入框。
- **移动端（`<= 640px` / `<= 720px`）**：
  - 保持紧凑双列服务网格（VPS 保持单列，`<= 320px` 回退单列）与吸顶分类快捷跳转条。
  - 设置弹窗在移动端为底部 Sheet；输入框字号保持 `16px` 防止 iOS 聚焦放大。
  - 含文字的按钮/胶囊使用 `min-height`（兼容 200% 缩放）；所有 `:hover` 样式包裹在 `@media (hover: hover) and (pointer: fine)` 内。
  - 移动端通用卡片规则使用 `:where(...)` 降低权重，避免覆盖 `paper` 等主题的版式。
- **纯图标模式（`[data-hide-title='1'][data-hide-desc='1']`）**：保持 2×2 等高托盘（`align-items: stretch`）、`50px` 紧凑图标方块、圆角跟随主题变量 `clamp(6px, var(--radius-icon), 14px)`，链接保留 `aria-label` 与暗色主题微亮底衬。
- **可访问性与动画**：
  - 关闭态的浮层/抽屉（`DockerDrawer`、`SettingsPopover`、`.engine-popover`）必须配合 `visibility: hidden` 与 `inert`，防止键盘聚焦到不可见控件。
  - 高频键盘交互（搜索下拉）不做动画；常规过渡保持 `< 300ms` 且退场快于入场；尊重 `prefers-reduced-motion`。
  - 遵循 `frontend/src/lib/network.ts` 约定：优先信任服务端 `bootstrap.detected_mode`（`config.yaml`）。

---

## 4. 后端性能与安全红线

- **Docker 按需低负载轮询**：默认仅拉 `/containers/json?all=1`，仅抽屉打开（`?detail=1`）时拉取 `/stats?stream=false&one-shot=true` 并本地计算 CPU 差值（防 `uint64` 下溢）；无客户端活跃 >30s 自动降频至 60s；`Action()` 严格校验快照中已知容器 ID、阻止停止/重启 Nook 自身，且操作后仅做轻量列表刷新。
- **Host 采集**：`internal/host` 自动探测 `/host/proc/stat` 设置 `HOST_PROC`，初始采集异步启动并带 `2s` 超时上下文，防止休眠盘或挂起挂载阻塞启动。
- **用户资源沙箱**：`/icons/` 与 `/custom-wallpapers/` 必须通过 `os.OpenRoot` 服务、禁止目录列表，并附带 `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; sandbox` 与 `X-Content-Type-Options: nosniff`。
- **代理与鉴权安全**：仅在 `TRUSTED_PROXIES`（默认仅回环地址）内信任 `X-Real-IP` / `X-Forwarded-*`；登录限流 map 必须有容量上限；所有写操作 POST 接口保留 `requireCSRFHeader`（`X-Requested-With: nook`）；`Komari.InsecureSkipVerify` 默认 `false`。
- **连接与超时**：复用持久 `*http.Client` / `*http.Transport`（禁止每次轮询新建 Transport）；保持 `http.Server` 的 `ReadHeaderTimeout` / `ReadTimeout` / `WriteTimeout` / `IdleTimeout` / `MaxHeaderBytes`；`internal/config` 读取 YAML 禁用无限制 `os.ExpandEnv`，`Watch()` 退出时必须停掉 debounce timer。

---

## 5. Git 提交规范

- 使用英文 Conventional Commits（`<type>[optional scope]: <description>`，如 `perf(backend): ...`、`feat(ui): ...`、`fix: ...`）。
- 禁止提交 `.env`、本地 `config/`、构建产物 `nook` 二进制或 `frontend/dist/`。
