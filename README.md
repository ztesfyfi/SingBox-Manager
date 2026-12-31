# SingBox-Manager

轻量级、单 VPS 的 sing-box Web 管理面板，面向个人 VPS 运维，不提供机场计费或多租户售卖功能。

## 技术栈
- 后端：Go
- 前端：Vue 3 + TypeScript + Vite + Element Plus
- 数据库：SQLite
- 服务管理：systemd
- HTTPS：建议使用 Caddy 反向代理

## 当前状态
版本：0.1.0-dev（开发阶段；不是生产稳定版）

已实现：Go API、SQLite 版本化迁移、首次管理员创建、bcrypt 密码摘要、数据库会话、退出登录、基于 SQLite 持久化的 IP 登录失败限速、基础管理 API 鉴权；VLESS REALITY/TLS 入站与客户端入口管理、加密凭据、端口冲突预检、自动入口候选预览/批量写入、V2Ray 与 Mihomo 远程订阅，以及托管配置预览/显式应用流程。系统指标包含 CPU/内存/磁盘和主机网卡收发速率/累计值；网卡指标不是单个代理节点流量。已提供独立 systemd unit、受限 polkit 规则和 sing-box 配置事务（活动配置摘要防覆盖、候选校验、私有备份、原子替换、服务激活、托管 TCP 监听探测与失败回滚）；登录会话按管理员轮换，过期登录失败记录会清理，管理写操作与配置应用均有审计事件；托管配置健康应用后自动轮换备份并保留最近 10 份。V9 数据库迁移会先归档非默认旧配置，再移除未被运行逻辑使用的 `config_json` / `client_config_json` 占位列。V10 数据库迁移为订阅节点增加独立显示名称；订阅可保存节点范围、顺序和别名，节点原始名称不受订阅别名影响。V2Ray/Mihomo 订阅逐入口独立构建和校验，坏入口会被隔离并通过 `X-SingBox-Manager-Skipped-Entries` 响应头报告，不会拖垮其他有效入口。配置应用响应提供 `stage`、`rolled_back` 和 `backup_path`，便于确认失败阶段与备份位置。当前仍是 0.1.0-dev，不能视为生产稳定版；生产部署必须先完成下文的安全与运维前置条件。

## 自动入口生成器（核心候选生成已实现；域名/CDN 回源管理仍未完成）

借鉴 Hiddify 的模板化入口组合机制，根据域名、协议、传输方式和安全层生成多个客户端连接入口。默认设置：
- 自动生成：开启
- 全局入口上限：30
- REALITY 分类上限：10
- CDN 分类上限：10
- TLS 分类上限：10

分类允许重叠，例如 CDN + TLS 入口在全局只计 1 个，同时占用 CDN、TLS 两类额度。全局上限是硬限制；达到上限只跳过新候选项，不静默删除已有入口。生成器必须依据 sing-box 版本和模板兼容矩阵校验真实服务端/客户端配置，不能只生成分享链接。详细设计见 [自动入口生成器设计](docs/AUTO-ENTRY-GENERATOR.md)。

## Mihomo YAML 模板（已纳入仓库）

默认模板 `configs/mihomo/default.yaml` 以用户提供的 `cfp.yaml` 为基准，保留 DNS 防泄漏、Geo 数据更新及“国内直连、国外代理”规则顺序。节点由 Go 后端从本地 SQLite 数据生成，不依赖外部在线转换服务，也不保存原文件中的机场订阅 URL。生成器设计见 [Mihomo YAML 生成器](docs/MIHOMO-YAML-GENERATOR.md)。

## 远程订阅链接（V2Ray 与 Mihomo 已实现）

节点管理已提供独立的远程订阅 URL：V2Ray/V2RayN 兼容 Base64 URI 订阅，以及 Clash/Mihomo YAML 订阅；后续增加 sing-box 原生 JSON 输出。每种格式可独立命名、复制链接；二维码尚未实现。订阅采用高熵密钥，支持轮换、撤销和可选过期；只输出已启用且服务端配置验证通过的入口。订阅链接无需登录管理面板，采用高熵 token 摘要存储、轮换/撤销/过期及端点限流；反向代理访问日志脱敏与按需 IP/地域限制仍须由部署者配置。详细安全与格式要求见 [自动入口生成器设计](docs/AUTO-ENTRY-GENERATOR.md)。

## 安全原则
1. 面板与 sing-box 核心独立运行；核心停止时仍可进入面板修复。
2. 后端默认只监听 127.0.0.1，通过 HTTPS 反向代理对外访问。
3. 仅管理器专属的 sing-box 核心由本项目控制；不会通过通用服务名操作其他 systemd 服务。
4. 配置变更必须经过校验、备份、原子替换、重启和健康检查，失败回滚。
5. 节点流量只使用 sing-box 自身统计接口，不将 VPS 网卡总流量冒充节点流量。

## 本地开发

后端：进入 backend 目录，执行 go mod tidy，然后 go run ./cmd/server。

前端：进入 frontend 目录，执行 npm install 和 npm run dev。

详见 docs/ 下的路线图、架构和安全说明。

## 生产部署前置条件（当前版本不得跳过）

本仓库当前是开发版本。只有完成以下项目并由管理员验收后，才可考虑用于真实 VPS；CI 通过不等于生产安全认证。

- 使用独立的 `singbox-manager` / `singbox-core` 系统用户、目录和专属 `singbox-manager-core.service`；确认核心使用专属 unit `singbox-manager-core.service` 与独立配置路径 `/etc/singbox-manager/sing-box.json`，不会操作其他服务。
- API 仅绑定回环地址，通过 Caddy/可信反向代理提供 HTTPS；防火墙不得直接开放 API 端口。
- 反向代理必须关闭或脱敏 `/sub/{token}` 路径日志；按需配置来源 IP/地域访问策略，并正确限制可信代理来源，不能直接信任任意客户端转发头。部署在代理后时，必须通过 `SINGBOX_MANAGER_TRUSTED_PROXIES` 明确配置代理 IP/CIDR；只配置实际代理地址，不要填写整个公网网段。
- 首次启动生成的 `master.key` 必须立即离线备份到安全位置；数据库备份必须与对应密钥成套保存。丢失密钥将无法解密已保存凭据。
- 先安装并验证固定路径的 sing-box 二进制、核心/API systemd unit、polkit 最小权限规则和初始独立配置；确认 `sing-box check` 可用。
- 在非生产环境验证配置应用、失败回滚、重启恢复、订阅轮换/撤销和备份恢复；确认审计、监控和告警策略。
- 进行操作系统补丁、SSH/防火墙、文件权限、TLS 证书、SQLite/密钥备份恢复演练；生产环境应有 VPS 快照或可回滚备份。
- 不要将当前版本描述为具备节点级流量统计、自动 ACME、CDN 回源管理、完整审计、备份自动轮转或一键升级/恢复能力；这些仍有未完成项。当前审计覆盖管理写操作与配置应用，但尚非完整的安全审计平台。

部署步骤见 [deploy/README.md](deploy/README.md)。
