# 开发路线图

## V0.1.0 基础框架
- [x] 仓库与技术架构初始化
- [x] Go API 与健康检查基础版
- [x] SQLite 初始化、版本化迁移 V1-V10
- [x] 管理员初始化、登录和会话
- [x] 登录失败计数存入 SQLite，跨 API 重启保留（15 分钟窗口/5 次阈值）
- [x] Vue 3 管理界面基础版
- [x] CPU、内存、磁盘、网络监控（Linux 主机指标；网络显示实时速率和累计值，排除 loopback）
- [x] sing-box 可执行文件/版本只读检测；分别展示系统 `sing-box.service` 与管理器专属 `singbox-manager-core.service` 状态/配置路径，并提供各自配置检查
- [ ] sing-box 安装、启停和运行日志
- [x] 独立 systemd 核心/API unit、最小权限 polkit 规则、Caddy 反向代理与订阅 token 日志脱敏示例及安装说明

## V0.2.0 节点管理与协议模板
- [x] 真实 inbound 与客户端 entry 分离的数据模型和关联关系
- [x] VLESS REALITY/TCP（服务端/客户端配置构建、加密凭据和真实 sing-box 版本校验）
- [x] VLESS TLS/TCP（PEM 证书/私钥匹配与有效期校验、加密存储、服务端配置组装、客户端 sing-box 导出、固定 sing-box 版本真实校验；自动 ACME 续期待后续）
- [ ] Trojan、Shadowsocks（按 sing-box 版本能力逐步支持）
- [ ] 协议、传输、安全层模板及兼容矩阵
- [x] 多节点管理、数据库监听冲突检测及系统 socket 预检；socket 仅在 cgroup 精确证明属于专属核心 unit 时排除，PID 缺失、进程退出、权限不足及 cgroup 无法识别均按冲突处理
- [x] 服务端 inbound 与客户端入口成对生成和校验（REALITY/TLS）
- [x] 单入口 sing-box outbound JSON 导出（REALITY/TLS）
- [x] 多个客户端入口复用真实 inbound，不按入口创建独立进程
- [x] 单入口/托管配置预览与应用 API；前端已接入托管配置预览、摘要确认和显式应用，节点创建/删除交互已接入

## V0.3.0 自动入口生成器
- [x] 自动入口生成器设计文档
- [ ] 域名/接入端点管理（直连、CDN、备用等）
- [x] VLESS TCP REALITY/TLS 模板识别与候选预览；域名管理及更多模板待完成
- [x] 全局入口上限（默认 30；候选预览硬限制）
- [x] REALITY 分类上限（默认 10；候选预览硬限制）
- [x] CDN 分类上限（默认 10；额度计算已实现，候选生成待验证回源路径）
- [x] TLS 分类上限（默认 10；候选预览硬限制）
- [x] 分类可重叠、稳定指纹去重、全局与分类额度预览及批量事务写入时的额度复核
- [x] 稳定指纹去重与候选优先级排序；排除规则待完成
- [x] 候选预览、差异确认摘要、事务批量写入和额度复核；Vue 前端已接入设置、候选预览和确认生成，生成报告持久化待完成
- [x] 统一配置事务接入管理员应用 API（固定专属 unit、活动配置摘要防并发覆盖、校验/备份/原子替换/健康检查/失败回滚）；部署前仍需按说明安装专属 unit 与 polkit 规则

## V0.4.0 订阅管理
- [x] 确定 Mihomo 默认 YAML 模板（基于用户提供的 cfp.yaml，移除外部 Airport Provider，改为内部节点注入）
- [x] 明确 Go 后端本地生成 YAML，不调用第三方在线转换服务
- [x] V2Ray/V2RayN 兼容 Base64 URI 远程订阅（VLESS REALITY/TLS TCP；随机 token 摘要存储、轮换/撤销/过期、30 次/分钟限流）
- [x] Clash/Mihomo YAML 远程订阅（基于项目 cfp.yaml 模板，内部 yaml.v3 生成，REALITY/TLS TCP；CI 用 Mihomo v1.19.35 实际校验）（明确客户端兼容范围）
- [ ] sing-box 原生 JSON 订阅/配置输出
- [x] Mihomo YAML 生成后执行 YAML 解析、节点唯一性、策略组引用和规则目标校验，并在 CI 用 Mihomo 二进制实际检查
- [x] 每种格式独立订阅链接、名称、复制；创建/轮换后密钥仅在当前页面展示，关闭提示或离开订阅页即清除；二维码生成待完成
- [x] 高熵订阅密钥、摘要存储、轮换、撤销和可选过期
- [x] 节点筛选、排序、稳定名称（后端 V8/V10 关联与别名字段、all/selected 模式、订阅专属显示名称、选中节点顺序保存、V2Ray/Mihomo 输出过滤和前端范围/别名/顺序控件已通过 CI）
- [x] 订阅按客户端入口逐个构建最小 sing-box 配置并独立校验；单个入口凭据/UUID/配置失败只跳过该入口，不影响其他正常节点；响应头 `X-SingBox-Manager-Skipped-Entries` 报告跳过数量
- [x] 订阅端点限流、no-store 响应头及 sing-box 配置校验；反代访问日志脱敏需部署配置

- [x] Vue 前端订阅管理页（创建、列表、复制、轮换、撤销）；节点管理页支持创建/编辑/启停/删除客户端入口及创建/删除 VLESS REALITY/TLS 入站，UUID 仅创建时显示；编辑入口由后端重算稳定指纹，避免客户端提交旧指纹或伪造指纹。自动入口生成器和托管配置预览/应用页面已接入。入站编辑/启停已完成（数据库目标状态保存后需预览并显式应用）；二维码、域名/CDN 回源管理仍待完成

## V0.5.0 统计管理
- [ ] 基于 sing-box 官方统计能力的节点流量
- [ ] 历史记录、图表和日志

## V1.0.0 稳定版
- [ ] 安全加固、更新、备份恢复
- [ ] 安装卸载与迁移工具
- [ ] 模板扩展机制、审计与稳定性测试

## 安全与运维加固（进行中）

- [x] 登录失败计数持久化到 SQLite，重启不清零；清理过期记录并限制每个管理员仅保留最新会话
- [x] 管理 API 的所有已认证写操作自动记录来源 IP、HTTP 结果、资源类型和资源 ID（不记录请求体或密钥；登录/初始化事件独立记录）
- [x] 托管配置应用独立记录成功、失败、回滚成功/失败及候选配置 SHA-256 摘要（不记录凭据内容）；事务响应包含 stage、rolled_back、backup_path
- [x] 提供 Caddy token 路径日志脱敏示例与可选 IP allow-list 部署说明；地域策略由可信 CDN/WAF 执行
- [x] 订阅 token 30 次/分钟限速改为 SQLite 持久化，跨进程共享
- [x] master.key 首次启动日志警告、登录/初始化页与凭据操作弹窗的显著备份提醒
- [x] 配置应用事务校验/备份/原子替换/失败回滚测试、取消场景回滚测试、原文件 UID/GID/mode 恢复测试及生成额度并发竞争测试
- [x] 反向代理来源 IP 与 X-Forwarded-Proto 仅在显式可信代理 CIDR 内信任，默认只信任 loopback；补充链式转发、伪造头与异常输入测试
- [x] API 监听地址、数据库路径、数据目录与主密钥路径支持环境变量；专属核心 unit 名固定，避免扩大 systemd 控制权限
- [ ] sing-box 版本/能力兼容矩阵配置化
- [x] 配置事务健康检查除 systemd active 与 sing-box check 外，增加托管 VLESS TCP 监听端口短超时探测（CI 已验证）
- [x] 托管配置备份轮换：健康检查成功后保留最近 10 份，并始终保护本次事务的即时回滚备份；轮换失败不影响已成功应用的配置
- [x] 清理入站/客户端入口无实际用途的 config_json 与 client_config_json 占位字段；V9 迁移先归档非默认旧值再删除列，避免升级时丢失历史数据
- [x] 编辑界面协议/传输/安全层只读：入站编辑不暴露协议与传输修改，安全层编辑禁用；客户端入口协议/传输/安全层由关联入站派生，后端同时拒绝修改入站类型或迁移入口绑定
- [ ] 后端 httpapi 按领域拆包（路由注册已拆分为 auth/system/node/subscription；托管配置事务和 TLS 证书处理已独立为 managed_config.go、tls_config.go，节点 CRUD 与 REALITY/客户端导出也已有独立文件；当前仍共用 httpapi package，后续再评估拆子 package 的依赖边界）
- [ ] 生成报告持久化与历史查询
- [ ] Trojan、Shadowsocks 与 sing-box 原生 JSON 订阅
- [ ] sing-box 官方统计接口的节点级流量
- [ ] 前端路由/状态管理、危险操作差异展示
- [ ] 多架构发布、依赖漏洞扫描、一键安装升级及备份恢复


## 本轮收尾记录（2026-12-30）
- [x] 一次性 UUID/订阅 Token 的前端展示状态清理：UUID 提示关闭后清空局部值；订阅密钥提示可关闭清空，切换页面也清空。
- [x] 配置应用事务结果增加稳定阶段字段，API 成功/失败响应统一提供 `stage`、`rolled_back`、`backup_path` 和事务结果；前端失败提示展示阶段与回滚/备份状态。
- [x] README 同步当前逐入口订阅校验、健康探测、会话轮换、审计覆盖范围和生产部署可信代理要求，并明确尚未具备的功能。


## 本轮加固记录（2026-12-30）
- [x] #12 端口扫描失败关闭：socket 归属判定抽为可注入逻辑；只有精确识别 `singbox-manager-core.service` cgroup 才可排除，权限不足、进程退出、PID 缺失及格式异常均保留为冲突，并增加自动化测试。
- [x] #21 统一托管预览失效：所有入站、客户端入口、生成器资源的成功写请求都在统一 API 层清除旧预览，覆盖新增、编辑、启停、删除、凭据与生成器操作。
- [x] #22 统一前端 ApiError：保留 HTTP 状态、响应体、请求路径/方法和可选 Request ID；兼容 JSON、Problem JSON、纯文本与空响应，错误消息包含 HTTP 状态。


## 本轮订阅管理推进（2026-12-31）
- [x] V10 迁移：为 subscription_entries 增加 display_name，空值回退到客户端入口原名称。
- [x] 订阅管理 API 与前端编辑器：每个订阅可为选中节点设置独立显示名称，不修改全局入口名称；最长 64 字符，拒绝控制字符。
- [x] V2Ray 与 Mihomo 订阅输出应用订阅别名；两种格式均拒绝重复输出名称。
- [x] 公共 token 查询时加载节点筛选、顺序和别名；选中节点按订阅保存顺序输出。
- [x] 订阅更新行为已定义：all 模式动态包含所有启用且有效节点；selected 模式保留禁用节点关系，禁用/校验失败时临时跳过，重新启用/修复后自动恢复；删除节点由外键级联移除；入口参数变化使用最新值，非空别名保持不变，空别名回退到最新入口名称。
- [x] 禁用/恢复/删除行为专项回归测试：停用时临时跳过、重新启用后恢复、删除时级联清理订阅关系；CI 通过。


## 前端结构拆分
- [x] 抽离订阅状态、创建/轮换/撤销、节点筛选/排序/别名保存逻辑至 `frontend/src/composables/useSubscriptions.ts`，CI 通过。
- [x] 抽离入口生成器设置、候选预览、批量应用逻辑至 `frontend/src/composables/useEntryGenerator.ts`，CI 通过。
- [x] 抽离入站与客户端入口列表、表单、启停/编辑/删除和加载逻辑至 `frontend/src/composables/useNodes.ts`，前端构建、后端测试和编译均通过 CI。
- [x] 为拆出的 composables 增加单元测试与关键流程组件测试：覆盖 useSubscriptions、useEntryGenerator、useNodes，以及节点/生成器页面关键动作；Vitest、前端构建、后端测试和编译均通过 CI。
- [x] 将节点、订阅、生成器页面模板拆为独立 Vue 组件：`NodeManagementPage.vue`（含入站/客户端入口编辑弹窗）、`SubscriptionPage.vue`、`SubscriptionSelectionDialog.vue`、`EntryGeneratorPage.vue`；App.vue 已缩减至 483 行，页面状态与业务动作仍由 App/composables 统一协调。
