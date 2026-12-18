# Mihomo / Clash Meta YAML 生成器

## 基准模板

默认模板位于 `configs/mihomo/default.yaml`，以用户提供的 `cfp.yaml` 为基准。必须保留其基础设置、DNS 防泄漏、Geo 数据更新地址/周期，以及分流规则的顺序和动作：

1. `GEOSITE,private,DIRECT`
2. `GEOIP,private,DIRECT,no-resolve`
3. `GEOSITE,cn,DIRECT`
4. `GEOIP,CN,DIRECT,no-resolve`
5. `GEOSITE,geolocation-!cn,PROXY`
6. `MATCH,PROXY`

## 内部生成原则

- YAML 由 SingBox-Manager 的 Go 后端在本机生成；不得调用第三方在线转换服务。
- 节点数据只从项目自己的 SQLite 节点库读取。
- 不保留用户上传文件中的机场 URL、订阅令牌或其他私密订阅凭据。
- 不再使用模板里的外部 `proxy-providers/Airport`。节点管理器将已启用且服务端配置验证通过的节点写入 `proxies`。
- 生成器将同一批节点名称填入 `PROXY` 的手动选择列表和 `AUTO` 的自动测速列表；保留 `AUTO`、`DIRECT` 选择项。
- 输出使用 YAML 库序列化结构化数据，不通过字符串拼接转义节点名称、密码、SNI、路径等字段。
- 节点顺序稳定；用户自定义排序优先，其次使用稳定创建顺序。
- 不支持 Mihomo 的协议/传输/安全组合必须明确报错或跳过并说明原因，不能生成伪兼容配置。

## 订阅响应与校验

- 订阅端点只读取该订阅授权的节点，且只包含启用、验证通过的节点。
- 返回前解析生成的 YAML，并执行结构检查：必需顶层字段、代理名称唯一、策略组引用存在、规则目标存在。
- 可用时再用 Mihomo 的配置检查能力做兼容性验证；不能把 YAML 语法解析成功等同于客户端一定可运行。
- 成功响应使用 `application/yaml; charset=utf-8` 和 `Cache-Control: no-store`。
- 生成失败返回明确 HTTP 错误，不返回空白或损坏 YAML。
- 订阅密钥只存摘要；日志不得记录完整订阅 URL 或密钥。

## 安全和模板更新

- 默认模板作为项目版本控制的配置资产；运行时生成结果不得反向覆盖模板。
- 用户可在面板修改副本，但可随时恢复项目默认模板。
- 模板升级应展示差异；不得静默覆盖用户自定义规则。
- 规则自定义时默认保留原有规则顺序；新增规则的插入位置必须由用户明确选择。


## 当前实现状态

- Go 后端通过 `gopkg.in/yaml.v3` 解析和序列化模板，模板嵌入二进制；`backend/internal/mihomo/default.yaml` 与仓库规范模板 `configs/mihomo/default.yaml` 由测试强制保持字节一致。
- 从 SQLite 中读取启用的 VLESS TCP REALITY/TLS 入口，构建 Mihomo `vless` proxies；REALITY 使用 `servername`、`client-fingerprint: chrome` 和 `reality-opts.public-key/short-id`；TLS 使用 entry endpoint host 作为 SNI。
- 同一批节点填充 `PROXY` 手动组和 `AUTO` url-test 组，保留模板原有 DNS、Geo 数据配置及六条规则顺序。
- 生成前先组装并使用固定 sing-box 版本检查服务端配置；随后做 YAML 结构校验、代理名唯一性、策略组引用和规则目标检查。
- 订阅格式 `clash-yaml` 已接入统一订阅 token 生命周期，响应 `application/yaml` 与 `Cache-Control: no-store`。
- CI 固定下载官方 Mihomo v1.19.35 Linux amd64 Go 1.23 构建，验证 SHA-256，并运行 `mihomo -t -f` 检查生成配置。Mihomo VLESS 字段以官方文档为准。

目前只生成 VLESS TCP REALITY/TLS；CDN、WebSocket、gRPC、XHTTP 等入口在对应服务端路径和模板完成前不会伪造输出。
