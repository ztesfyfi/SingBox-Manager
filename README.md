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

已实现：Go API、SQLite 初始化、首次管理员创建、bcrypt 密码摘要、登录会话、退出登录、登录失败限制、基础管理 API 鉴权，以及 Vue 管理界面、Linux CPU/内存/磁盘/网络监控。网络指标为排除 loopback 后的主机网卡累计值，不代表单个代理节点流量。已增加 Linux 主机资源监控、sing-box 可执行文件/版本/服务状态只读检测，以及 sing-box check 配置验证。当前仍是开发版本，尚未实现 sing-box 安装、启停和配置写入。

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
