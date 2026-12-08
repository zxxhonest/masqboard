# Dnsmasq WebUI

[English](./README.en.md) | 简体中文

一个轻量、零数据库依赖的 **Dnsmasq Web 管理与实时监控控制台**。基于 **Golang + Vue 3** 构建，可编译为单个可执行文件直接部署在 Ubuntu / Debian 等 `systemd` 宿主机上，安全地管理 `/etc/dnsmasq.conf`，并通过 `journald` 实时洞察 DNS 解析延迟、缓存命中率与 DHCP 租约状态。

---

## 核心特性

- **无数据库、单二进制部署**：前端静态资源通过 Go `embed.FS` 内嵌，配置完全以 `/etc/dnsmasq.conf` 为唯一事实来源，统计数据与近期日志全部常驻有界内存（重启时自动从 `journald` 回放最近 24 小时日志预热）。
- **无损局部读写 `/etc/dnsmasq.conf`**：不全面接管配置文件，完整保留原有注释与 WebUI 未涉及的手工高级配置；支持**暂存界面变更 → Diff 预览 → 一键「保存并应用」**（进程互斥锁 + `flock` 文件锁 → 局部修改 → `dnsmasq --test` 语法校验 → 自动 `.bak` 备份 → 原子替换 → 重启服务生效）。
- **毫秒级延迟与命中率监控（Dashboard）**：
  - 响应结果占比分布（缓存命中 `Cached` / 本地规则 `Local` / 上游解析 `Upstream` / `NXDOMAIN` / 规则拦截 `Blocked` / 失败超时）。
  - 查询延迟分布直方图与 `P50 / P95 / P99` 统计（基于 `journald` 微秒时间戳 + `log-queries=extra` 序号配对）。
  - QPS 与缓存命中率趋势图、Top 查询域名、Top 活跃客户端（自动关联 DHCP 主机名）、上游 DNS 性能对比、Top `NXDOMAIN`。
- **DNS 与 DHCP 全功能配置**：
  - 上游 DNS 管理（支持按域名分流指定上游及一键测速）。
  - 本地静态解析与屏蔽规则（`host-record`、`address` 泛域名、`cname`、`0.0.0.0` 拦截）。
  - DHCP 地址池（`dhcp-range`）、静态 IP 绑定（`dhcp-host`，支持从活跃租约一键转入）、DHCP 选项（`dhcp-option`）与实时租约列表。
- **解析日志查询与实时流**：支持按域名、客户端、响应状态、记录类型、慢查询耗时多维检索，支持 WebSocket 实时日志流与一键加白/屏蔽。
- **服务控制与内置诊断**：`systemd` 启停/重启、`SIGHUP` 平滑重载与一键清缓存、原始配置在线编辑与 `.bak` 一键回滚、内置本机 DNS 解析诊断工具。
- **中英双语界面**：右上角支持实时切换中文 / English，偏好持久化保存。
- **内置 `--mock` 模式**：无需安装 Dnsmasq 或 `systemd`，可在 Windows / macOS / Linux 本地一键启动模拟环境体验全部功能。

---

## 前置条件（生产环境）

为了在仪表盘中统计毫秒级延迟与缓存命中率，`/etc/dnsmasq.conf` 需要满足以下两项日志条件：

1. 开启扩展查询日志：`log-queries=extra`（可在 WebUI「DNS 配置管理 → 基础与安全参数」中直接开启）。
2. 日志输出保持走 `systemd-journald`（**不要**使用 `log-facility=/path/to/file.log` 重定向到普通文本文件）。

---

## 快速体验（Mock 模式）

环境要求：Go 1.21+、Node.js 18+（仅构建前端时需要）。

```bash
# 1. 构建前端静态资源
cd web
npm install
npm run build
cd ..

# 2. 启动带模拟数据的后端（Windows 可避开保留端口，如 127.0.0.1:18080）
go run ./cmd/server --mock --listen 127.0.0.1:18080
```

打开浏览器访问 `http://127.0.0.1:18080` 即可体验完整功能。

---

## 编译与宿主机部署（Ubuntu / Debian）

### 1. 编译单文件二进制

在构建机（Linux / Windows / macOS）上先构建前端，再交叉编译 Linux 二进制：

```bash
# 构建前端
cd web && npm install && npm run build && cd ..

# 编译 Linux amd64（如果是 ARM64 服务器请改为 GOARCH=arm64）
GOOS=linux GOARCH=amd64 go build -o dnsmasq-webui ./cmd/server
```

### 2. 部署到 systemd

```bash
# 上传二进制文件并赋予执行权限
sudo install -m 0755 dnsmasq-webui /usr/local/bin/dnsmasq-webui

# 安装 systemd 服务单元
sudo cp deploy/dnsmasq-webui.service /etc/systemd/system/dnsmasq-webui.service
sudo systemctl daemon-reload
sudo systemctl enable --now dnsmasq-webui
```

访问 `http://<服务器IP>:8080` 即可使用。

> **权限说明**：读写 `/etc/dnsmasq.conf`、读取 `journald` 日志及执行 `systemctl restart dnsmasq` 默认需要 `root` 权限运行该服务。若只允许内网访问，建议配合防火墙或设置 `DNSMASQ_UI_PASSWORD` 开启登录认证。

---

## 命令行参数与环境变量

| 参数 | 环境变量 | 默认值 | 说明 |
| :--- | :--- | :--- | :--- |
| `--listen` | `DNSMASQ_UI_LISTEN` | `:8080` | HTTP 监听地址 |
| `--conf` | `DNSMASQ_UI_CONF` | `/etc/dnsmasq.conf` | Dnsmasq 主配置文件路径 |
| `--lease-file` | `DNSMASQ_UI_LEASES` | `/var/lib/misc/dnsmasq.leases` | DHCP 租约文件兜底路径（优先读配置中的 `dhcp-leasefile`） |
| `--lock-file` | `DNSMASQ_UI_LOCK` | `/run/dnsmasq-webui.lock` | 写入配置文件时的文件锁路径 |
| `--dnsmasq-bin` | `DNSMASQ_BIN` | `dnsmasq` | `dnsmasq` 可执行文件路径（用于 `--test` 校验） |
| `--service` | `DNSMASQ_SERVICE` | `dnsmasq` | `systemd` 服务名称与 `journalctl -u` 单元名 |
| `--mock` | `DNSMASQ_UI_MOCK` | `false`（Windows 默认 `true`） | 开启模拟模式，不依赖真实 Dnsmasq 与 `journald` |
| `--warmup` | - | `24h` | 启动时从 `journald` 回放预热的历史时长 |
| `--ring-size` | - | `50000` | 内存中保留的最大解析记录条数 |
| `--password` | `DNSMASQ_UI_PASSWORD` | 空（不鉴权） | 可选管理员登录密码 |

---

## 项目结构

```text
DnsmasqUI/
├── cmd/server/main.go          # 程序入口与优雅退出
├── internal/
│   ├── api/                    # Gin REST API、WebSocket 日志流中心
│   ├── appconfig/              # 启动参数与环境变量加载
│   ├── confparser/             # /etc/dnsmasq.conf 无损局部读写、写锁与 --test 校验
│   ├── journal/                # journald 微秒日志消费、extra 状态机配对与 Mock 生成器
│   ├── leases/                 # dhcp.leases 读取与 IP->主机名映射
│   ├── model/                  # 领域模型定义
│   ├── service/                # systemctl 控制、SIGHUP、/proc 监控与 DNS 诊断
│   └── stats/                  # 1440 分钟聚合桶（P50/P95/P99）与环形缓冲区
├── web/                        # Vue 3 + TypeScript + Vite + ECharts 前端工程
├── deploy/                     # systemd unit 示例文件
├── webui.go                    # embed.FS 内嵌 web/dist
└── LICENSE                     # MIT 开源协议
```

---

## 开发与测试

```bash
# 运行后端单元测试
go test -v ./...

# 前后端分离热更新开发（前端 :5173 代理 API 到后端）
# 终端 1：
go run ./cmd/server --mock --listen 127.0.0.1:8080
# 终端 2：
cd web && npm run dev
```

---

## 开源协议

本项目采用 [MIT License](./LICENSE) 开源，你可以自由地复制、修改、分发或用于商业与个人项目。
