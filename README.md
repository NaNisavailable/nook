# Nook

个人 NAS / Homelab 启动页：一个页面放下所有服务入口、书签、主机与 Docker 状态，打开即现。

![Nook paper 主题](docs/images/paper.svg)

| scenic 壁纸主题 | sidebar 深色主题 |
|---|---|
| ![Nook scenic 主题](docs/images/scenic.svg) | ![Nook sidebar 主题](docs/images/sidebar.svg) |

- **快**：Go 单二进制内嵌前端，首屏数据直接写进 HTML，打开零等待（见[速度](#速度)）
- **局域网 / 远程自动切换**：在家用内网地址、出门用远程地址，每张卡片有小标签标明实际走哪条
- **可选鉴权**：设一个环境变量即启用 Key 登录，不设就是无鉴权
- **Docker 管理**：抽屉里看容器状态，可直接停止 / 重启
- 8 套主题、全局直打搜索、主机与 Komari 节点监控、配置热重载
- 站点名字可在设置里自定义（覆盖 `config.yaml` 的 `title`，清空回退），改完即时生效

## 快速开始

```bash
git clone https://github.com/NaNisavailable/nook.git
cd nook
cp config.example/*.yaml config/   # 复制配置模板（config/icons 是内置图标，别删）
cp docker-compose.example.yml docker-compose.yml   # compose 自己创建，不进 git
cp .env.example .env               # 必填：本地变量（鉴权 Key 等）放这里，不进 git；没有 .env 容器起不来
docker compose up -d --build
```

打开 `http://<你的IP>:12345`。改 `config/` 下的 YAML 保存即生效，不用重启。

更新：`git pull && docker compose up -d --build`。`docker-compose.yml`、`.env`、`config/` 都不进 git，你改的端口 / 路径 / 网络和变量 pull 都不会覆盖。

## 配置

只改三个文件，都在 `config/` 下：`services.yaml`（服务卡片）、`bookmarks.yaml`（书签）、`config.yaml`（标题、主题、网络规则等）。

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

关键字段：

| 字段 | 作用 |
|---|---|
| `url_lan` | 局域网模式下卡片打开的地址 |
| `url_remote` | 远程模式下卡片打开的地址 |
| 只填一个 | 另一模式下自动回退到这个地址，卡片标签会标明实际用的模式（回退时标签带描边，悬停有说明） |
| `network.lan_hosts` / `network.remote_hosts` | 在 `config.yaml` 里定义哪些访问入口算局域网 / 远程，支持 `*` 通配 |
| `NOOK_AUTH_KEY` | 环境变量，设了才启用鉴权，见下 |

`config.yaml` 其余字段（主题、搜索引擎、主机/Docker 轮询等）看 `config.example/config.yaml` 里的注释即可。

## 局域网 / 远程自动判断

按你打开 Nook 的入口地址判断，不用手动切：

| 你从哪里打开 Nook | 模式 | 卡片用哪个地址 |
|---|---|---|
| `192.168.x.x`、`10.x`、`172.16–31.x`、`localhost`、`*.local` | 局域网 | `url_lan` |
| `*.nas`（如 `home.nas:666`）、`*.ts.net`、公网域名 | 远程 | `url_remote` |

- 每张卡片右下角有「局域网」或「远程」小标签，一眼看出实际走哪条；回退到另一模式地址时标签带描边。
- 设置里可手动切换模式，但只对当前入口生效：换个入口地址打开会重新自动判断，不会粘住。
- 规则可改：`config.yaml` 的 `network.lan_hosts` / `network.remote_hosts`。

> 卡片走了局域网地址但你以为该走远程？先看标签：带描边说明这个服务没填 `url_remote`，在 `services.yaml` 里补上即可。

## 鉴权（可选）

在 `.env` 里填一串长随机字符（没有就先 `cp .env.example .env`），然后重启容器：

```bash
NOOK_AUTH_KEY=请换成一串足够长的随机字符
```

`.env` 不进 git，`git pull` 更新 compose 也不会冲掉你的 Key。

- 不设 = 无鉴权，和旧版一致。
- 设了之后，未登录只看到一个极轻的验证页（不加载 App、不下发任何服务数据）；输 Key 时可选保持登录 1 天 / 7 天（默认）/ 30 天 / 永久。
- 所有接口（含 Docker 停止 / 重启）都要求登录；退出在「设置 → 账户」。
- 改掉或删掉 `.env` 里的 `NOOK_AUTH_KEY` 并重启容器，即可换 Key（旧登录随之失效）或关闭鉴权。
- 连续输错 5 次限速 10 分钟。公网访问请放在 HTTPS 反向代理之后（局域网 HTTP 下 Cookie 不带 Secure）。
- **反向代理部署（Lucky / Nginx / Caddy 等）**：默认仅信任回环地址的 `X-Forwarded-*` 头。若反向代理的来源 IP 位于局域网或 Docker 网桥（如 `172.17.0.1`、`192.168.x.x`），请在 `.env` 中设置 `TRUSTED_PROXIES=<反代 IP 或 CIDR>`（例如 `TRUSTED_PROXIES=127.0.0.1/32,172.17.0.0/16,192.168.0.0/16`），否则所有访客会共享同一个登录限流桶，且 HTTPS 反代下 Cookie 不会带 `Secure`。

## Docker 控制

挂载了 Docker socket 时（compose 默认已挂），页面会出现 Docker 抽屉：看每个容器状态，可直接**停止**（带确认）/ **重启**，已停止的显示**启动**。没挂 socket 就自动隐藏，不报错。

注意：没开鉴权时，任何能打开页面的人都能停容器。暴露到局域网之外前请先设 `NOOK_AUTH_KEY`。

## 速度

首屏是第一优先级，做法就四条：

1. **数据内联**：服务列表和监控快照直接写进首屏 HTML，没有请求瀑布，打开即现。
2. **包小**：前端用 Preact，首屏 JS 约 20KB（gzip）；设置面板、Docker 抽屉按需加载，不进首屏。
3. **缓存足**：带哈希的静态资源一年强缓存，HTML 带 ETag，内容没变返回 304。
4. **鉴权零开销**：已登录只多一次本地签名校验（微秒级），请求数不变；未登录的验证页只有约 3KB。

## 其他

- **主题**：右上角设置切换，8 套（含自定义壁纸：图片放 `config/images/`，设置里填 `/custom-wallpapers/文件名`，或填外部 URL）。
- **搜索**：页面任意位置直接打字（或按 `/`）聚焦搜索，同时搜服务、书签、容器；`@g`/`@b`/`@ddg`/`@bd`/`@gh` 切搜索引擎。
- **Komari 节点探针**：只在 `.env` 配置 `KOMARI_URL` + `KOMARI_API_KEY`，重启容器生效；设置界面不再提供填写。若 Komari 使用自签 HTTPS 证书，可在 `.env` 中额外设置 `KOMARI_INSECURE_SKIP_VERIFY=true`（默认 `false`）。旧版存在 `config/data/` 的 key 和缓存文件已不再读取，请把 key 挪到 `.env`（文件可自行删除）。节点卡片用分组 `layout: "vps"` + 条目 `komari_key`。
- **本地编译**（不用 Docker）：需 Go 1.24+ 与 Node 22+，`make build` 后 `PORT=8080 CONFIG_DIR=./config ./nook`。
