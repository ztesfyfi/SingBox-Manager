# 入站与客户端入口解耦及配置安全规范

## 核心原则
客户端看到的多个入口由模板组合生成，但客户端入口不等于真实服务端入站。必须分离管理两个对象：

- **真实 inbound**：sing-box 实际监听的服务端资源，包含协议、监听地址、端口、传输/安全配置、凭据引用、启用状态和配置版本。
- **客户端 entry**：客户端使用的连接视图，包含关联 inbound、显示名称、连接域名/IP、端口、协议、传输、安全层、SNI、Host、路径、Reality 公共参数、模板、稳定指纹、启停状态和排序。

一个 inbound 可以关联多个 entry。entry 的客户端参数变化（例如显示名称、客户端域名/SNI、订阅排序）不应无故创建新 inbound 或重启 sing-box。只有真实监听或服务端协议行为需要变化时，才修改 inbound 并进入服务端配置应用流程。

默认由一个 sing-box 核心进程承载多个真实 inbound。禁止为每个客户端 entry 启动独立 sing-box 进程。每个 entry 必须映射到真实 inbound，或映射到明确配置且可验证的 CDN/反向代理/回源链路，不能生成没有服务端路径支撑的假入口。

## 核心协议实施顺序
1. VLESS + REALITY + TCP：首要实现，先完成服务端 inbound 与客户端 entry 双向生成和校验。
2. VLESS + TLS + TCP：第二优先。
3. Trojan、Shadowsocks 等：后续按目标 sing-box 版本的真实能力扩展。

模板必须声明协议、传输、安全层兼容矩阵、必需参数、参数格式、sing-box 版本要求，以及服务端和客户端两侧的生成规则。禁止将不兼容维度做笛卡尔积，也不得把 REALITY 当成普通 CDN TLS 隧道。

## 端口冲突检测：硬性阻断
新增或修改 inbound 时，必须在保存前和应用前进行冲突检测：

- 检查数据库中已管理的 inbound，以及系统当前监听端口。
- 系统预检通过 Linux `ss -H -lntup` 扫描 TCP/UDP socket，尽可能识别进程名和 PID。
- 管理 API `GET /api/v1/system/listeners` 提供当前监听列表；`POST /api/v1/inbounds/check-port` 提供单端口预检。
- 保存启用中的 inbound 时再次扫描；扫描工具不可用或失败时 fail closed，拒绝保存。
- 不能只比较端口数字；必须考虑监听 IP 重叠，包括 0.0.0.0、::、具体 IPv4/IPv6 地址及双栈行为。
- 检查 TCP/UDP 等实际绑定语义；不能仅因协议名称不同就假设同端口可以共享。
- 冲突时阻止保存/应用，显示冲突地址、端口和占用服务；不自动换端口、不覆盖现有监听。
- 运行时端口扫描仅是预检，最终还要通过 sing-box 配置检查和服务健康检查。

## REALITY 客户端配置输出
- 服务端 REALITY 私钥和客户端 UUID 使用主密钥 AES-GCM 加密存储，AAD 绑定 inbound/entry ID。
- 客户端出口只返回 VLESS REALITY outbound 所需的服务器地址、端口、UUID、SNI、REALITY 公钥、Short ID 和 uTLS 指纹。
- 客户端导出接口必须登录鉴权，不得包含服务端私钥。
- 当前支持单入口 sing-box outbound JSON 导出；V2Ray Base64 与 Mihomo YAML 订阅仍属于后续阶段。
- 生成的客户端与服务端配置必须通过固定版本 sing-box 的真实 `check` 验证。

## 配置变更安全事务：不可绕过
所有影响 sing-box 服务端配置的变更必须统一由配置应用服务执行，禁止 HTTP handler 或页面直接写配置文件、重启服务。固定流程：

1. 获取配置变更互斥锁，检查当前配置版本/摘要，防止并发覆盖。
2. 生成完整候选配置，校验数据模型、模板兼容性、必需参数和端口冲突。
3. 在受限权限下写入与正式配置位于同一文件系统的临时文件；正式配置保持不变。
4. 使用目标 sing-box 二进制执行 sing-box check -c <临时配置>；失败立即终止。
5. 对当前生效配置及必要元数据创建带时间戳的备份，并验证备份可读。
6. 使用同一文件系统内的原子 rename 替换配置，避免半写入状态。
7. 受控重载/重启 sing-box，等待服务状态和健康检查。
8. 成功后记录配置版本、结果和审计日志。
9. 任一步失败则恢复备份并检查服务恢复状态；回滚失败必须作为严重故障明确报告，不能伪报成功。

流程还必须具备超时、互斥、幂等保护；备份权限不得宽于原配置。当前事务实现已覆盖候选校验、摘要防并发覆盖、备份校验、同目录临时文件、原子替换、目录同步、受控激活、健康检查和失败回滚；但目录 symlink/race 防护、回滚备份元数据保留、完整事务审计及端到端测试仍需进一步加固，不能将文档流程描述视为全部安全控制均已验收。对 Hiddify 等现有服务，未经用户明确授权不得停止、覆盖或迁移。

## 低资源与稳定性要求
- 客户端入口数量与 sing-box 进程数量不得线性绑定。
- 只有真实服务端监听资源才占用监听端口。
- 能复用 inbound 的客户端入口优先复用，不复制相同服务端配置。
- entry 纯客户端字段变更只更新数据库和订阅输出，不触发 sing-box 重启。
- 删除 entry 时先解除引用；只有没有任何 entry 引用且用户明确确认，才允许删除 inbound。
- 配置生成应采用预览/差异确认，失败不影响当前运行配置。
- 自动入口生成器的全局上限 30、REALITY/CDN/TLS 分类上限各 10 继续生效；分类可重叠，全局入口按 entry 去重计数。

## 验收标准
- 一个真实 inbound 能生成多个合法客户端 entry，且不额外创建进程或监听端口。
- VLESS REALITY/TCP 和 VLESS TLS/TCP 的服务端与客户端配置均可生成并通过目标版本校验。
- 端口冲突（含通配地址和 IPv4/IPv6 重叠）会阻止应用并给出明确原因。
- 故意提供无效配置时，正式配置保持不变；替换后模拟健康检查失败时能恢复备份。
- 纯客户端 entry 修改不重启 sing-box；真实 inbound 修改才触发安全应用事务。
- 任何失败或回滚失败都有明确状态和审计记录。


## 独立 systemd 核心服务与受控应用

仓库提供以下独立部署单元：
- `deploy/systemd/singbox-manager-core.service`：只运行 SingBox-Manager 管理的 sing-box 核心，固定读取 `/etc/singbox-manager/sing-box.json`，不接管系统 `sing-box.service` 或 Hiddify。
- `deploy/systemd/singbox-manager.service`：管理 API 使用独立低权限用户运行，默认只监听 `127.0.0.1:8080`。
- `deploy/polkit/50-singbox-manager-core.rules`：只允许 `singbox-manager` 用户重启 `singbox-manager-core.service`，不授予其他 unit 的管理权限。

安装前必须由管理员创建 `singbox-manager` 与 `singbox-core` 系统用户/组，并将核心配置目录设置为 API 用户可写、核心组可读。初始配置文件必须存在，建议使用不含入站的最小合法 sing-box 配置，属主 `singbox-manager`、属组 `singbox-core`、权限 `0640`。核心服务以 `singbox-core` 运行，API 用户加入 `singbox-core` 附加组。

配置预览接口会返回当前活动配置的 SHA-256。应用接口必须同时携带预览返回的 `active_config_sha256`（作为 `expected_active_sha256`）和 `config_sha256`（作为 `expected_candidate_sha256`）。服务端会重新生成候选配置并核对摘要，避免预览后数据库数据变化导致应用了未经确认的新候选配置；活动配置摘要则防止外部修改的配置遭覆盖。应用过程只会调用固定的 `singbox-manager-core.service`；验证、原子替换、重启和健康检查失败时恢复备份。原配置的属主、属组和权限会在原子替换时保留。

注意：首次部署需要先按部署说明安装 sing-box、系统用户/组、polkit 规则及两个 unit，再启用核心服务。缺少 polkit 授权或专属 unit 时，应用会失败并触发配置回滚；不会回退到重启系统通用 sing-box 服务，更不会操作 Hiddify。


## VLESS + TLS + TCP

VLESS TLS/TCP 与 REALITY 使用相同的 inbound/client-entry 解耦模型，但安全参数互斥：
- 服务端证书通过管理员接口上传 PEM 证书链和私钥；Go 在保存前检查证书/私钥匹配、证书生效时间和过期时间。
- 证书链和私钥以 AES-GCM 加密写入 inbound secrets，不在列表或证书信息接口返回私钥。
- TLS 证书更新必须显式设置 `reset=true`；证书信息接口仅返回 SAN DNS 名称和有效期。
- 服务端配置使用 sing-box TLS 的 `certificate` 与 `key` PEM 字段；不写入客户端 entry 域名。
- 客户端 sing-box outbound 使用 entry endpoint host 作为 TLS SNI，启用 uTLS Chrome 指纹；导出不包含服务端证书私钥。
- UUID 生成、服务端配置组装、预览/应用均支持 VLESS TLS/TCP。
- CI 使用固定 sing-box 1.14.9 二进制检查生成的 TLS 服务端配置；单测覆盖证书与私钥不匹配、证书过期、加密存储和客户端私钥隔离。

当前证书由管理员提供和轮换；自动 ACME 申请/续期尚未实现。