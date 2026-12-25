# Nook

个人 NAS 和 Homelab 启动页。用 Go 编译成单个二进制并内嵌 Preact 前端，服务入口、书签、主机状态和 Docker 容器都放在一个页面里。

![Nook paper 主题](https://cdn.jsdelivr.net/gh/NaNisavailable/nook@main/docs/images/paper.svg)

| scenic 壁纸主题 | sidebar 深色主题 | 移动端 |
|---|---|---|
| ![Nook scenic 主题](https://cdn.jsdelivr.net/gh/NaNisavailable/nook@main/docs/images/scenic.svg) | ![Nook sidebar 主题](https://cdn.jsdelivr.net/gh/NaNisavailable/nook@main/docs/images/sidebar.svg) | ![Nook 移动端](https://cdn.jsdelivr.net/gh/NaNisavailable/nook@main/docs/images/mobile.svg) |

- 服务端把服务列表、书签和初始监控快照直接写进首屏 HTML，当前构建首屏静态资源约 33.0KB gzip（HTML 壳 1.3KB + JS 21.0KB + CSS 10.7KB），共 3 个请求；内联配置与遥测体积随服务数量变化。
- 根据访问域名自动判断局域网或远程地址，卡片角标标明当前走哪条线路。
- 设置一个环境变量就能启用 Key 鉴权，不设时跳过登录。
- 挂载 Docker socket 后，可在抽屉里查看中文状态并停止、重启或启动容器。
- 提供 8 套主题（含可换壁纸的 `scenic` 浅色/深色玻璃）、移动端双列布局、吸顶分类跳转和纯图标模式。
- 在页面任意位置直接打字或按 `/` 搜索服务、书签和容器，支持 `@g`/`@b`/`@ddg`/`@bd`/`@gh` 切搜索引擎。

## 快速开始

```bash
git clone https://github.com/NaNisavailable/nook.git
cd nook
cp config.example/*.yaml config/   # 复制配置模板（config/icons 是内置图标，别删）
cp docker-compose.example.yml docker-compose.yml   # compose 自己创建，不进 git
cp .env.example .env               # 必填：本地变量（鉴权 Key 等）放这里，不进 git；没有 .env 容器起不来
docker compose pull                # 拉取 j4995210101/nook:latest
docker compose up -d
```

打开 `http://<你的IP>:12345`。修改 `config/` 下的 YAML 保存后自动生效，不需要重启容器。

更新时执行 `git pull && docker compose pull && docker compose up -d`。默认使用预构建镜像 `j4995210101/nook:latest`，不需要在 NAS 上编译；如需本地构建，把 `docker-compose.yml` 里的 `image: j4995210101/nook:latest` 改为 `build: .`，再执行 `docker compose up -d --build`。`docker-compose.yml`、`.env` 和 `config/` 都不进 git，拉取代码不会覆盖你的端口、路径、网络或环境变量。

## 配置

平时只需要改 `config/` 下的三个文件：`services.yaml`（服务卡片）、`bookmarks.yaml`（书签）和 `config.yaml`（标题、默认主题、网络规则和轮询间隔）。

最小可用的 `services.yaml`：

```yaml
groups:
  - name: "影音"
    items:
      - name: "Emby"
        icon: "/icons/emby.png"        # 图标放 config/icons/，用 /icons/文件名 引用
        description: "影音媒体中心"
        url_lan: "http://192.168.1.10:8096"
        url_remote: "https://emby.example.com"
        container: "emby"              # 可选：关联 Docker 容器，卡片显示状态点
```

常用字段说明：

| 字段 | 作用 |
|---|---|
| `url_lan` | 局域网模式下卡片打开的地址 |
| `url_remote` | 远程模式下卡片打开的地址 |
| 只填一个 | 另一模式下自动回退到已填地址，标签带描边提示，悬停显示说明 |
| `network.lan_hosts` / `network.remote_hosts` | 在 `config.yaml` 里定义哪些入口域名算局域网或远程，支持 `*` 通配 |
| `NOOK_AUTH_KEY` | 在 `.env` 中设置后启用鉴权 |
| `TRUSTED_PROXIES` | 经非回环反向代理访问时，在 `.env` 里填写反代 IP 或 CIDR |
| `KOMARI_URL` / `KOMARI_API_KEY` | 在 `.env` 中同时设置后启用 Komari 节点探针 |
| `KOMARI_INSECURE_SKIP_VERIFY` | Komari 使用自签 HTTPS 证书时设为 `true`，默认 `false` |

其余选项（默认主题、搜索引擎、主机磁盘路径与轮询间隔）看 `config.example/config.yaml` 里的注释。

## 局域网与远程自动判断

Nook 按你打开页面时用的入口地址决定线路：

| 你从哪里打开 Nook | 模式 | 卡片用哪个地址 |
|---|---|---|
| `192.168.x.x`、`10.x`、`172.16~31.x`、`localhost`、`*.local` | 局域网 | `url_lan` |
| `*.nas`（如 `home.nas:666`）、`*.ts.net`、公网域名 | 远程 | `url_remote` |

每张卡片右下角会显示「局域网」或「远程」小标签。如果只填了一侧地址，回退时标签会带描边。你也可以在设置里临时切换模式，这个选择只对当前入口生效，换个入口地址打开时会重新自动判断。

## 鉴权与反向代理

在 `.env` 里填入一串长随机字符并重启容器即可开启登录验证（没有 `.env` 时先 `cp .env.example .env`）：

```bash
NOOK_AUTH_KEY=请换成一串足够长的随机字符
```

不设置 `NOOK_AUTH_KEY` 时直接进入首页。启用后，未登录访问只返回一个约 3KB 的验证页，不下发任何服务数据或监控信息；登录时可选保持 1 天、7 天（默认）、30 天或永久。所有 API 和静态资源 `/icons/`、`/custom-wallpapers/` 都需要登录，退出入口在「设置 > 账户」。修改或删除 `NOOK_AUTH_KEY` 并重启容器，原有登录态会失效或关闭鉴权。

连续输错 5 次会限流 10 分钟。如果经 Lucky、Nginx 或 Caddy 等反向代理访问，且反代的来源 IP 在 Docker 网桥或局域网（例如 `172.17.0.1`、`192.168.x.x`），请在 `.env` 里配置：

```bash
TRUSTED_PROXIES=127.0.0.1/32,172.17.0.0/16,192.168.0.0/16
```

服务端默认只信任回环地址的 `X-Forwarded-*` 头。不填 `TRUSTED_PROXIES` 的话，所有经反代进入的访客会共用同一个限流桶，HTTPS 反代下的 Cookie 也不会带 `Secure`。

## Docker 管理

挂载 Docker socket 后（`docker-compose.example.yml` 默认已挂），顶栏会出现 Docker 抽屉。容器状态、健康检查和运行时长会显示为中文，筛选栏也支持直接搜「运行中」「已停止」「健康」。

只有在打开抽屉时，服务端才会按需拉取容器 CPU 和内存占用；无活跃客户端超过 30 秒后轮询自动降频到 60 秒。抽屉里可以启动已停止容器，或者重启、停止运行中的容器（停止和重启运行中容器需要二次确认），并自动保护 Nook 自身容器不被误停。

注意 Docker socket 即使挂为 `:ro` 也允许通过 API 启停容器，暴露到局域网外之前请先设置 `NOOK_AUTH_KEY`。

## 速度与缓存

服务端在输出 HTML 时直接内联 `window.__BOOTSTRAP__` 和 `window.__TELEMETRY__`，页面挂载阶段不再重复请求一次配置和监控。前端基于 Preact，设置面板和 Docker 抽屉按需懒加载。

带哈希的 `/assets/*` 返回一年 `immutable` 缓存，HTML 带 `ETag` 和预压缩 gzip。本地 `/icons/` 和 `/custom-wallpapers/` 资源由服务端根据文件纳秒级 `mtime` 自动追加 `?v=` 版本号，并返回 30 天 `private, max-age=2592000, immutable` 强缓存：日常访问不会触发多余 304，替换同名图标或壁纸后刷新页面就能拿到新文件。两类用户目录均通过 `os.OpenRoot` 隔离并附带沙箱 CSP 响应头。

## 界面、主题与探针

- 主题切换在右上角设置里，共 8 套：`paper`、`industrial`、`sidebar`、`code`、`desk`、`scenic`、`brutal`、`velvet`。选择 `scenic` 时可切换浅色或深色玻璃，自定义壁纸放入 `config/images/` 后填 `/custom-wallpapers/文件名`，也可填外部图片 URL。
- 设置里可以自定义站点标题（留空回退 `config.yaml` 的 `title`），并单独开关主机状态栏、卡片标题和简介；同时隐藏标题和简介后会切换为紧凑纯图标模式。
- 手机端使用双列服务网格、吸顶搜索框和分类快捷跳转条，设置弹窗改为底部抽屉。
- Komari 节点探针通过 `.env` 的 `KOMARI_URL` 和 `KOMARI_API_KEY` 配置，重启容器生效；如果 Komari 使用自签 HTTPS 证书，可额外加上 `KOMARI_INSECURE_SKIP_VERIFY=true`（默认为 `false`）。节点卡片在 `services.yaml` 中使用分组 `layout: "vps"` 和条目 `komari_key`。

## 本地编译

不用 Docker 时，需要 Go 1.24+ 和 Node 22+：

```bash
make build
PORT=8080 CONFIG_DIR=./config ./nook
```
