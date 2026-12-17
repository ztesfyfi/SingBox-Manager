# SingBox-Manager

轻量级、单 VPS 的 sing-box Web 管理面板，面向个人 VPS 运维，不提供机场计费或多租户售卖功能。

## 技术栈
- 后端：Go
- 前端：Vue 3 + TypeScript + Vite + Element Plus
- 数据库：SQLite
- 服务管理：systemd
- HTTPS：建议使用 Caddy 反向代理

## 当前状态
版本：0.1.0-dev（基础框架阶段）

已实现：Go API、SQLite 初始化、首次管理员创建、bcrypt 密码摘要、登录会话、退出登录、登录失败限制、基础管理 API 鉴权，以及 Vue 管理界面、Linux CPU/内存/磁盘/网络监控。网络指标基于排除 loopback 后的主机网卡计数，前端显示实时收发速率和累计值，不代表单个代理节点流量。已增加 sing-box 可执行文件/版本/服务状态只读检测，以及 sing-box check 配置验证。当前仍是开发版本，尚未实现 sing-box 安装、启停和配置写入；CI 与部署验证通过前不要部署到生产 VPS。

## 自动入口生成器（设计已确定，尚未实现）

借鉴 Hiddify 的模板化入口组合机制，根据域名、协议、传输方式和安全层生成多个客户端连接入口。默认设置：
- 自动生成：开启
- 全局入口上限：30
- REALITY 分类上限：10
- CDN 分类上限：10
- TLS 分类上限：10

分类允许重叠，例如 CDN + TLS 入口在全局只计 1 个，同时占用 CDN、TLS 两类额度。全局上限是硬限制；达到上限只跳过新候选项，不静默删除已有入口。生成器必须依据 sing-box 版本和模板兼容矩阵校验真实服务端/客户端配置，不能只生成分享链接。详细设计见 [自动入口生成器设计](docs/AUTO-ENTRY-GENERATOR.md)。

## Mihomo YAML 模板（已纳入仓库）

默认模板 `configs/mihomo/default.yaml` 以用户提供的 `cfp.yaml` 为基准，保留 DNS 防泄漏、Geo 数据更新及“国内直连、国外代理”规则顺序。节点由 Go 后端从本地 SQLite 数据生成，不依赖外部在线转换服务，也不保存原文件中的机场订阅 URL。生成器设计见 [Mihomo YAML 生成器](docs/MIHOMO-YAML-GENERATOR.md)。

## 远程订阅链接（设计已确定，尚未实现）

节点管理将提供独立的远程订阅 URL：V2Ray/V2RayN 兼容 Base64 URI 订阅，以及 Clash/Mihomo YAML 订阅；后续增加 sing-box 原生 JSON 输出。每种格式可独立命名、复制链接和生成二维码。订阅采用高熵密钥，支持轮换、撤销和可选过期；只输出已启用且服务端配置验证通过的入口。订阅链接无需登录管理面板，但会进行密钥校验和访问限流。详细安全与格式要求见 [自动入口生成器设计](docs/AUTO-ENTRY-GENERATOR.md)。

## 安全原则
1. 面板与 sing-box 核心独立运行；核心停止时仍可进入面板修复。
2. 后端默认只监听 127.0.0.1，通过 HTTPS 反向代理对外访问。
3. 未经明确确认，不停止、覆盖或迁移 Hiddify 等现有服务。
4. 配置变更必须经过校验、备份、原子替换、重启和健康检查，失败回滚。
5. 节点流量只使用 sing-box 自身统计接口，不将 VPS 网卡总流量冒充节点流量。

## 本地开发

后端：进入 backend 目录，执行 go mod tidy，然后 go run ./cmd/server。

前端：进入 frontend 目录，执行 npm install 和 npm run dev。

详见 docs/ 下的路线图、架构和安全说明。
