# Soso

Soso 是一个单机代理聚合控制面，用于管理 Shadowsocks / SOCKS5 上游、生成带认证的 SOCKS5 入口，并通过 sing-box 完成健康选路、自动故障转移和最低延迟选择。

当前版本不会远程接管其他服务器。它管理安装所在机器的一份 sing-box 配置，适合作为 DMIT、VMISS 等线路机上的独立控制面。

## 功能

- 上游节点：Shadowsocks、SOCKS5、启停、TCP 健康检查和连续失败计数。
- 聚合出口：多个上游组成一个 SOCKS5 入口，支持自动故障转移和最低延迟模式。
- 访问凭据：为每个入口设置用户名和密码，生成完整 `socks5://` 链接。
- 来源控制：IP/CIDR 白名单和黑名单。黑名单优先；存在白名单时，未列入白名单的来源会被拒绝。
- 分流规则：指定域名直接从本机出口访问，不进入家宽上游。
- 配置安全：生成候选配置后执行 `sing-box check`，通过后原子替换；服务重启失败时恢复旧配置。
- 版本记录：保存应用历史，支持重新校验后回滚。
- 单文件运行：React 前端构建产物嵌入 Go 二进制，运行时只需要数据库和 sing-box。

## 本地演练

需要 Go 1.24+ 和 Node.js 20+。

```powershell
npm install
npm run build
go run ./cmd/soso -dry-run -demo
```

打开 `http://127.0.0.1:8090`。演练数据全部使用 RFC 5737 示例地址，不包含生产凭据，也不会执行 `sing-box` 或 `systemctl`。

## 构建

```bash
npm ci
npm run test:web
npm run build
go test ./...
go build -trimpath -o bin/soso ./cmd/soso
```

前端产物位于 `web/dist` 并嵌入二进制。构建前必须先运行 `npm run build`。

## 生产配置

环境变量示例见 `.env.example`。常用参数：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `SOSO_LISTEN` | `127.0.0.1:8090` | 管理页面监听地址 |
| `SOSO_DATA` | `data/soso.db` | SQLite 数据库 |
| `SOSO_SINGBOX_BINARY` | `sing-box` | sing-box 可执行文件 |
| `SOSO_SINGBOX_CONFIG` | `data/sing-box.json` | Soso 管理的活动配置 |
| `SOSO_SINGBOX_SERVICE` | `sing-box` | 重启的 systemd 服务名 |
| `SOSO_ADMIN_USER` | 空 | HTTP Basic 管理用户 |
| `SOSO_ADMIN_PASSWORD` | 空 | HTTP Basic 管理密码 |
| `SOSO_DRY_RUN` | `false` | 仅做结构校验，不执行系统命令 |

当监听地址不是 loopback 时，程序会拒绝在未配置管理员用户名和密码的情况下启动。推荐让 Soso 只监听 `127.0.0.1`，再使用 HTTPS 反向代理、Cloudflare Access 或 VPN 暴露管理入口。

生产应用配置需要运行账户能够：

1. 写入 `SOSO_SINGBOX_CONFIG`。
2. 执行 `sing-box check -c <候选配置>`。
3. 执行 `systemctl restart <SOSO_SINGBOX_SERVICE>`。

`deploy/soso.service` 是参考 unit，默认未安装。请根据实际 sing-box 路径、权限和 systemd 加固策略调整。

## 配置流程

1. SQLite 读取上游、聚合组、来源规则和直连域名。
2. 生成 sing-box SOCKS 入站、上游出站、`urltest` 自动选择器和路由规则。
3. 候选文件使用 `0600` 权限写入活动配置同目录。
4. 非演练模式调用 `sing-box check`。
5. 校验通过后执行同文件系统原子替换并重启服务。
6. 重启失败时恢复旧文件，并记录失败版本和事件。

## 安全说明

- 数据库和配置包含代理凭据，目录权限应限制为管理服务账户可读。
- Soso 不向跨域来源开放 API，所有写请求只接受 JSON。
- 公网管理入口必须使用 HTTPS 和额外访问控制。
- 不要将生产 `.env`、数据库、sing-box 配置或截图提交到 Git。
- 演练模式只验证生成器结构，不等价于真实 `sing-box check`。

## API

管理页面使用同源 JSON API：

- `GET /api/state`
- `POST|PUT|DELETE /api/upstreams`
- `POST|PUT|DELETE /api/groups`
- `PUT /api/access`
- `POST /api/config/validate`
- `POST /api/config/apply`
- `POST /api/config/rollback`
- `GET /api/config/export`

启用 `SOSO_ADMIN_USER` / `SOSO_ADMIN_PASSWORD` 后，页面和 API 都使用 HTTP Basic 认证。
