# 架构说明

浏览器通过 HTTPS 访问 Caddy（可选反向代理），再转发到 Go API。Go API 使用 SQLite，并通过独立模块读取主机指标、检测和管理 sing-box。

面板作为独立 systemd 服务运行，不依赖 sing-box 进程存活。API 默认只绑定 127.0.0.1。对 sing-box 的启停、安装和配置写入必须经过独立服务层，禁止在 HTTP handler 中拼接 shell 命令。

目录约定：backend/cmd/server 为入口；backend/internal/config 为配置；backend/internal/httpapi 为 API；backend/internal/store 为 SQLite；backend/internal/singbox 为核心适配层；frontend/src 为 Vue 页面；deploy 为部署模板。

默认不自动安装、不自动启动、不接管现有代理服务。发现端口或服务冲突时应报告并等待管理员决策。
