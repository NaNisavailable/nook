# Nook

极速、轻量、多风格的个人 NAS / Homelab 启动页。采用 **Go 单二进制 + 内嵌 Preact/Vite 前端** 构建，冷启动仅 **~1ms**，首页 HTML 内联首屏配置与监控快照，打开即现。

## 核心特性

- **极致首屏速度**：
  - Go 编译为单一静态二进制（约 `7MB`），内存占用低。
  - 首屏数据内联注入 `index.html` 并启用 Gzip 流式压缩，无首屏请求瀑布流。
  - 前端基于 Preact，打包体积仅 ~`18KB` gzip；零外部字体依赖。
- **8 套真正不同布局与配色的风格**（右上角 `设置` 一键切换，选择后自动关闭，支持 `Esc` 退出）：
  - **素纸画报** (`paper`，默认)：米白宣纸、编辑风两列无框分栏
  - **工业极简** (`industrial`)：机械按键质感卡片 + 安全橙
  - **侧栏工作台** (`sidebar`)：暖岩炭固定左栏导航 + 琥珀焦糖
  - **代码终端** (`code`)：Tokyo Night IDE + `❯` 命令提示符 + 等宽注释计数
  - **轻盈桌面** (`desk`)：顶部横向状态条 + 居中方砖图标
  - **波普积木** (`brutal`)：奶油底 + 粗黑描边硬边偏移阴影 + 芥末黄
  - **深夜书房** (`velvet`)：深墨绿 + 香槟黄铜 + 窄栏阅览室
  - **自定义壁纸** (`scenic`)：内置 4 张晴海/山海/奥克兰海港壁纸，支持自定义 URL 或本地壁纸，并提供浅/深双态液态玻璃质感
- **访问网络自动识别**（可在 `设置` 内手动切换覆盖）：
  - 通过 `192.168.*` / `localhost` / `*.local` 等内网地址访问时，自动使用 `url_lan`
  - 通过 `*.nas` / `*.ts.net` / 公网域名访问时，自动使用 `url_remote`
  - 仅填写 `url_remote` 的外网服务在局域网模式下会自动回退到远程地址
- **全局直打搜索**：
  - 在页面任意位置直接输入字符（或按 `/`）立即聚焦搜索框
  - 同时搜索服务、书签、Docker 容器，并自动识别 URL/IP 回车直达
  - 支持搜索引擎下拉及快捷前缀：`@g`（Google）、`@b`（Bing）、`@ddg`（DuckDuckGo）、`@bd`（Baidu）、`@gh`（GitHub）
- **实时监控与优雅降级**：
  - 主机 CPU / 内存 / 磁盘监控（可在 `设置` 中隐藏）
  - 仅在挂载并成功连接 Docker Socket 时自动显示 `Docker` 状态抽屉；未挂载时自动隐藏
  - 支持 **Komari 节点探针**（可在网页 `设置 → 节点探针 (Komari)` 直接填写 URL 与 API Key，也可通过 `.env` 配置）；未配置数据时节点卡片自动隐藏空进度条，不会报错或显示占位垃圾数据
- **个性化与热重载**：
  - 支持切换显示标题、显示简介（双关时自动进入极简图标 + 悬浮提示模式）、显示主机状态
  - 所有服务分类与书签栏支持折叠并记住状态
  - 修改 `config.yaml`、`services.yaml`、`bookmarks.yaml` 即时热重载，无需重启容器

---

## 目录结构

```text
nook/
├── config.example/          # 配置示例模板（首次部署复制到 config/）
│   ├── config.yaml
│   ├── services.yaml
│   └── bookmarks.yaml
├── config/                  # 运行时配置目录（个人配置文件已加入 .gitignore）
│   ├── icons/               # 内置服务与书签图标
│   ├── images/              # 自定义本地壁纸（访问路径 /custom-wallpapers/<文件名>）
│   └── data/                # 运行时数据（如 komari-secret.json, komari.json）
├── docker-compose.yml
├── Dockerfile
└── .env.example
```

---

## 快速部署

### 方式一：Docker Compose（推荐）

```bash
git clone https://github.com/NaNisavailable/nook.git
cd nook

# 复制配置模板（保留仓库内置的 config/icons 图标目录）
cp config.example/*.yaml config/

# 可选：如果需要通过环境变量配置 Komari Key
cp .env.example .env

# 构建并启动
docker compose up -d --build
```

启动后访问：`http://<你的IP>:12345`

### 方式二：群晖 Synology 部署（`/volume1/ssd_new/docker`）

1. SSH 登录群晖后拉取代码到 `/volume1/ssd_new/docker/nook`：

```bash
mkdir -p /volume1/ssd_new/docker
cd /volume1/ssd_new/docker
git clone https://github.com/NaNisavailable/nook.git

cd /volume1/ssd_new/docker/nook
cp config.example/*.yaml config/
mkdir -p config/data config/images
```

2. 在 `/volume1/ssd_new/docker/nook/docker-compose.yml` 使用以下配置（或在 DSM Container Manager 的「项目」中新建项目，路径选择 `/volume1/ssd_new/docker/nook`）：

```yaml
services:
  nook:
    build: .
    container_name: nook
    restart: unless-stopped
    ports:
      - "12345:8080"
    environment:
      - TZ=Asia/Shanghai
      - PORT=8080
      - CONFIG_DIR=/config
      # - NOOK_AUTH_KEY=change-me-to-a-long-random-key # 可选：启用访问 Key 鉴权
      - KOMARI_API_KEY=${KOMARI_API_KEY:-}
    volumes:
      - /volume1/ssd_new/docker/nook/config:/config
      - /var/run/docker.sock:/var/run/docker.sock:ro
      - /proc:/host/proc:ro
```

> 如需监控指定存储卷，可额外按只读挂载并修改 `config/config.yaml` 中的 `host.disk_path`；如不需要 Docker 容器监控，移除 `/var/run/docker.sock` 挂载即可，前端会自动隐藏 Docker 按钮。

3. 启动容器：

```bash
cd /volume1/ssd_new/docker/nook
docker compose up -d --build
```

4. 后续更新代码：

```bash
cd /volume1/ssd_new/docker/nook
git pull
docker compose up -d --build
```

### 方式三：本地 Go 编译运行

需要 Go 1.24+ 与 Node.js 22+：

```bash
cp config.example/*.yaml config/
make build
PORT=8080 CONFIG_DIR=./config ./nook
```

---

## 配置说明

所有 YAML 配置文件放在 `config/` 目录，保存后自动热重载，无需重启容器。

### 1. 基础配置 `config/config.yaml`

- `title`：页面标题
- `default_theme`：默认风格（`paper` / `industrial` / `sidebar` / `code` / `desk` / `brutal` / `velvet` / `scenic`）
- `search.default_provider`：`google` / `bing` / `duckduckgo` / `baidu` / `github`
- `search.open_in_new_tab`：点击卡片或搜索结果是否新标签页打开
- `search.suggestions`：是否启用搜索联想
- `network.lan_hosts` / `network.remote_hosts`：自动识别局域网 / 远程访问的域名或网段规则（支持 `*` 前/后缀通配）
- `host.label` / `host.disk_path` / `host.poll_interval_seconds`：主机状态显示名称、磁盘路径与轮询间隔
- `docker.enabled` / `docker.socket` / `docker.poll_interval_seconds`：Docker 监控开关与 Socket 路径

### 访问鉴权（可选）

在环境变量中设置 `NOOK_AUTH_KEY` 后启用鉴权；**不设置则保持无鉴权**，与旧版本行为一致。

```yaml
    environment:
      - NOOK_AUTH_KEY=请换成一串足够长的随机字符
```

- 启用后，未登录访问只会看到一个极轻的验证页（不加载 App、不内联任何服务数据）；输入 Key 后可选择保持登录 1 天 / 7 天（默认）/ 30 天 / 永久。
- 登录态是 HttpOnly 签名 Cookie，服务端只做本地 HMAC 校验，不查存储，已登录首屏速度不受影响。
- 所有 API（含 Docker 停止 / 重启）与图标、自定义壁纸目录都要求登录；静态 JS/CSS 资源放行（不含用户数据）。
- 退出登录在页面「设置 → 账户」里。改掉或删除 `NOOK_AUTH_KEY` 并重启容器即可更换 Key（旧 Cookie 随之失效）或关闭鉴权。
- 连续输错 5 次会限速 10 分钟。注意：局域网 HTTP 下 Cookie 不带 Secure 标志，如需公网访问请放在 HTTPS 反向代理之后。

### 2. 服务配置 `config/services.yaml`

```yaml
groups:
  - name: "影音与自动化"
    icon: "/icons/media.svg"
    # 可选：layout: "vps" 用于节点卡片；columns: 2..6 控制网格列数
    items:
      - name: "Emby"
        icon: "/icons/emby.png"
        description: "影音媒体中心"
        url_remote: "https://emby.example.com"
        url_lan: "http://192.168.1.10:8096"
        container: "emby" # 可选：关联 Docker 容器状态圆点
```

- 仅填 `url_remote` 时，在局域网模式下会自动回退到 `url_remote` 并显示 `远程` 小标签。
- 图标可直接放到 `config/icons/` 下，使用 `/icons/文件名` 引用。

### 3. 书签配置 `config/bookmarks.yaml`

```yaml
groups:
  - name: "常用"
    items:
      - name: "GitHub"
        icon: "/icons/github.svg"
        url: "https://github.com/"
```

### 4. Komari 节点探针配置（二选一）

- **方式 A（推荐，网页直接配置）**：点击右上角 `设置` → 展开底部的 **`节点探针 (Komari)`** → 填入 Komari 地址与 API Key → 点击 `保存`。
  - 该配置懒加载，完全不影响首屏加载速度。
  - Key 以 `0600` 权限保存在 `config/data/komari-secret.json`，**API 接口永不回显明文 Key**。
  - 后续仅修改 URL 时可将 API Key 留空，系统会自动保留已保存的 Key。
- **方式 B（配置文件 + `.env`）**：在 `config/config.yaml` 中设置 `komari.enabled: true` 和 `komari.url`，并在 `.env` 中设置 `KOMARI_API_KEY=...`。

若服务分组中设置了 `layout: "vps"` 与 `komari_key`，当未配置 Komari 或暂无数据时，卡片仍可正常点击，并自动隐藏空进度条与 `--` 占位数据。

### 5. 自定义壁纸

将图片放入 `config/images/` 目录（如 `bg.webp`），然后在 `设置` → 切换到 `自定义壁纸` 风格 → 在输入框填入 `/custom-wallpapers/bg.webp` 并点击 `应用` 即可。也支持直接填入外部图片 URL。
