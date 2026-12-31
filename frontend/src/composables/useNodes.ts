import { ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'

interface InboundRecord {
  id: string
  name: string
  protocol: string
  transport: string
  security: string
  listen_address: string
  listen_port: number
  ipv6_only: boolean
  enabled: boolean
  config_version: number
}
interface EntryRecord {
  id: string
  inbound_id: string
  name: string
  endpoint_host: string
  endpoint_port: number
  security: string
  enabled: boolean
  fingerprint: string
  sort_order: number
  category_tags?: string[]
}
const inbounds = ref<InboundRecord[]>([])
const entries = ref<EntryRecord[]>([])
const {
  subscriptions, subscriptionsLoading, subscriptionName, subscriptionFormat,
  subscriptionBusy, selectionDialog, selectionBusy, selectionTarget,
  selectionMode, selectionDraft, selectionNames, issuedToken, issuedURL,
  loadSubscriptions, clearIssuedCredentials, createSubscription,
  openSubscriptionSelection, moveSelectedEntry, saveSubscriptionSelection,
  rotateSubscription, revokeSubscription,
} = useSubscriptions(request, entries)
const {
  generatorSettings, generatorCandidate, generatorPlan, generatorBusy,
  generatorSettingsBusy, loadGenerator, saveGeneratorSettings,
  previewGenerator, applyGeneratorPlan,
} = useEntryGenerator(request, inbounds, loadNodes)
const nodesLoading = ref(false)
const inboundDialog = ref(false)
const inboundBusy = ref(false)
const editingInboundId = ref('')
const inboundForm = ref({ config_version: 0, name: '', security: 'reality', listen_address: '0.0.0.0', listen_port: 443, ipv6_only: false, enabled: true, handshake_server: 'www.microsoft.com', handshake_port: 443, certificate_pem: '', private_key_pem: '' })
const entryDialog = ref(false)
const entryBusy = ref(false)
const editingEntryId = ref('')
const entryForm = ref({ inbound_id: '', name: '', endpoint_host: '', endpoint_port: 443 })
const managedPreview = ref<any>(null)
const managedBusy = ref(false)



const networkRates = ref({ rxBytesPerSecond: 0, txBytesPerSecond: 0 })
let previousNetwork: { rx: number; tx: number; at: number } | undefined
const singBoxStatus = ref<{installed:boolean;version?:string;service:string;config?:string;message?:string;managed_service?:string;managed_config?:string}>({installed:false,service:'检测中'})
const checkingConfig = ref(false)
let metricsTimer: number | undefined

function formatBytes(value?: number) {
  if (value === undefined || !Number.isFinite(value)) return '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let amount = value
  let index = 0
  while (amount >= 1024 && index < units.length - 1) { amount /= 1024; index++ }
  return amount.toFixed(index === 0 ? 0 : 1) + ' ' + units[index]
}

async function refreshMetrics() {
  try {
    const next = await request('/api/v1/system/metrics') as SystemMetrics
    const now = Date.now()
    if (next.network && previousNetwork) {
      const seconds = (now - previousNetwork.at) / 1000
      if (seconds > 0 && next.network.rx_bytes_total >= previousNetwork.rx && next.network.tx_bytes_total >= previousNetwork.tx) {
        networkRates.value = {
          rxBytesPerSecond: (next.network.rx_bytes_total - previousNetwork.rx) / seconds,
          txBytesPerSecond: (next.network.tx_bytes_total - previousNetwork.tx) / seconds,
        }
      }
    }
    if (next.network) previousNetwork = { rx: next.network.rx_bytes_total, tx: next.network.tx_bytes_total, at: now }
    metrics.value = next
  } catch { /* Keep the dashboard usable if metrics are temporarily unavailable. */ }
  try { singBoxStatus.value = await request('/api/v1/sing-box/status') }
  catch { /* The panel remains available if sing-box detection fails. */ }
}

async function checkSingBoxConfig() {
  if (checkingConfig.value) return
  checkingConfig.value = true
  try {
    const result = await request('/api/v1/sing-box/check', {})
    ElMessage.success(result.output || '配置检查通过')
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '配置检查失败')
  } finally {
    checkingConfig.value = false
  }
}

async function checkManagedSingBoxConfig() {
  if (checkingConfig.value) return
  checkingConfig.value = true
  try {
    const result = await request('/api/v1/sing-box/managed/check', {})
    ElMessage.success(result.output || '管理器专属配置检查通过')
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '管理器专属配置检查失败')
  } finally {
    checkingConfig.value = false
  }
}

function startMetricsPolling() {
  void refreshMetrics()
  if (metricsTimer === undefined) metricsTimer = window.setInterval(refreshMetrics, 10000)
}

class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly body: unknown,
    readonly path: string,
    readonly method: string,
    readonly requestId?: string,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

function apiErrorMessage(payload: unknown): string {
  if (typeof payload === 'string') return payload.trim() || '请求失败'
  if (payload && typeof payload === 'object') {
    const value = payload as { error?: unknown; message?: unknown; detail?: unknown }
    for (const candidate of [value.error, value.message, value.detail]) {
      if (typeof candidate === 'string' && candidate.trim()) return candidate
    }
  }
  return '请求失败'
}

async function request(path: string, body?: unknown, method?: string): Promise<any> {
  const httpMethod = (method || (body !== undefined ? 'POST' : 'GET')).toUpperCase()
  const response = await fetch(path, {
    method: httpMethod,
    credentials: 'include',
    headers: body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })
  const contentType = response.headers.get('content-type') || ''
  const raw = await response.text()
  let result: any = raw
  if (raw && (contentType.includes('application/json') || contentType.includes('+json'))) {
    try { result = JSON.parse(raw) } catch { result = { error: '服务器返回了无效 JSON 响应', raw } }
  } else if (!raw) {
    result = {}
  }
  if (!response.ok) {
    const requestId = response.headers.get('x-request-id') || undefined
    throw new ApiError(apiErrorMessage(result) + ' (HTTP ' + response.status + ')', response.status, result, path, httpMethod, requestId)
  }
  // A successful mutation to any node or generator resource invalidates the
  // preview immediately, regardless of which UI action initiated the request.
  if (httpMethod !== 'GET' && /^\/api\/v1\/(inbounds|client-entries|entry-generator)(\/|$)/.test(path)) {
    managedPreview.value = null
  }
  return result
}

async function loadNodes() {
  nodesLoading.value = true
  try {
    const [inboundResult, entryResult] = await Promise.all([
      request('/api/v1/inbounds'),
      request('/api/v1/client-entries'),
    ])
    inbounds.value = inboundResult.items || []
    entries.value = entryResult.items || []
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '节点列表加载失败')
  } finally {
    nodesLoading.value = false
  }
}

function handlePageSelect(index: string) {
  activePage.value = index as PageState
  issuedToken.value = ''
  issuedURL.value = ''
  if (activePage.value === 'subscriptions') { void loadSubscriptions(); void loadNodes() }
  if (activePage.value === 'nodes' || activePage.value === 'generator') void loadNodes()
  if (activePage.value === 'generator') void loadGenerator()
}




async function previewManagedConfig() {
  managedBusy.value = true
  try {
    managedPreview.value = await request('/api/v1/sing-box/managed/preview', {})
    ElMessage.success('配置候选已通过 sing-box 校验')
  } catch (error) { managedPreview.value = null; ElMessage.error(error instanceof Error ? error.message : '配置预览失败') }
  finally { managedBusy.value = false }
}
async function applyManagedConfig() {
  const preview = managedPreview.value
  if (!preview?.apply_ready || !preview?.active_config_sha256 || !preview?.config_sha256) return
  try {
    await ElMessageBox.confirm('这将原子替换专用 sing-box 配置并重启 singbox-manager-core.service。不会操作 Hiddify。确认应用？', '应用 sing-box 配置', { type: 'warning', confirmButtonText: '确认应用' })
    managedBusy.value = true
    const result = await request('/api/v1/sing-box/managed/apply', { expected_active_sha256: preview.active_config_sha256, expected_candidate_sha256: preview.config_sha256 })
    ElMessage.success(result.applied ? '配置已应用，核心服务健康检查通过' : '配置未应用（阶段：' + (result.stage || '未知') + '）')
    managedPreview.value = null
    await refreshMetrics()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      if (error instanceof ApiError && error.body && typeof error.body === 'object') {
        const detail = error.body as { stage?: string; rolled_back?: boolean; backup_path?: string; error?: string }
        const rollback = detail.rolled_back ? '；已回滚并恢复旧配置' : (detail.backup_path ? '；回滚未确认，请检查备份：' + detail.backup_path : '')
        ElMessage.error((detail.error || error.message) + '（阶段：' + (detail.stage || '请求校验') + '）' + rollback)
      } else ElMessage.error(error instanceof Error ? error.message : '配置应用失败')
    }
  }
  finally { managedBusy.value = false }
}
function openInboundDialog() {
  editingInboundId.value = ''
  inboundForm.value = { config_version: 0, name: '', security: 'reality', listen_address: '0.0.0.0', listen_port: 443, ipv6_only: false, enabled: true, handshake_server: 'www.microsoft.com', handshake_port: 443, certificate_pem: '', private_key_pem: '' }
  inboundDialog.value = true
}
function editInbound(inbound: InboundRecord) {
  editingInboundId.value = inbound.id
  inboundForm.value = { config_version: inbound.config_version, name: inbound.name, security: inbound.security, listen_address: inbound.listen_address, listen_port: inbound.listen_port, ipv6_only: inbound.ipv6_only, enabled: inbound.enabled, handshake_server: '', handshake_port: 443, certificate_pem: '', private_key_pem: '' }
  inboundDialog.value = true
}
async function toggleInbound(inbound: InboundRecord) {
  if (inboundBusy.value) return
  try {
    await ElMessageBox.confirm('这只会修改数据库中的目标状态；运行中的核心不会立即变化。请随后执行配置预览并显式应用。继续？', inbound.enabled ? '停用入站' : '启用入站', { type: 'warning' })
    inboundBusy.value = true
    await request('/api/v1/inbounds', { id: inbound.id, expected_config_version: inbound.config_version, name: inbound.name, protocol: inbound.protocol, transport: inbound.transport, security: inbound.security, listen_address: inbound.listen_address, listen_port: inbound.listen_port, ipv6_only: inbound.ipv6_only, enabled: !inbound.enabled })
    ElMessage.success('入站目标状态已保存；请预览并应用配置后才会影响运行中的核心')
    managedPreview.value = null
    await loadNodes()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') ElMessage.error(error instanceof Error ? error.message : '切换入站状态失败')
  } finally { inboundBusy.value = false }
}
async function saveInbound() {
  if (inboundBusy.value) return
  const form = inboundForm.value
  if (!form.name.trim() || !form.listen_address.trim() || !Number.isInteger(Number(form.listen_port)) || Number(form.listen_port) < 1 || Number(form.listen_port) > 65535) {
    ElMessage.error('请填写有效的入站名称、监听地址和端口')
    return
  }
  if (!editingInboundId.value && form.security === 'reality' && (!form.handshake_server.trim() || !Number.isInteger(Number(form.handshake_port)) || Number(form.handshake_port) < 1 || Number(form.handshake_port) > 65535)) {
    ElMessage.error('请填写有效的 REALITY 握手域名和端口')
    return
  }
  if (!editingInboundId.value && form.security === 'tls' && (!form.certificate_pem.trim() || !form.private_key_pem.trim())) {
    ElMessage.error('TLS 入站必须同时提供 PEM 证书和私钥，避免创建不可用入站')
    return
  }
  inboundBusy.value = true
  const editing = Boolean(editingInboundId.value)
  const id = editingInboundId.value || crypto.randomUUID()
  let inboundCreated = false
  try {
    await request('/api/v1/inbounds', { id, expected_config_version: form.config_version, name: form.name.trim(), protocol: 'vless', transport: 'tcp', security: form.security, listen_address: form.listen_address.trim(), listen_port: Number(form.listen_port), ipv6_only: form.ipv6_only, enabled: form.enabled })
    inboundCreated = !editing
    if (!editing && form.security === 'reality') {
      await request('/api/v1/inbounds/' + id + '/reality/credentials', { handshake_server: form.handshake_server.trim(), handshake_port: Number(form.handshake_port) })
    } else if (!editing) {
      await request('/api/v1/inbounds/' + id + '/tls/certificate', { certificate_pem: form.certificate_pem, private_key_pem: form.private_key_pem })
    }
    inboundDialog.value = false
    editingInboundId.value = ''
    managedPreview.value = null
    ElMessage.success(editing ? '入站资料已更新；请预览并应用配置后才会影响运行中的核心' : '服务端入站及安全凭据已保存；请预览并应用配置')
    await loadNodes()
  } catch (error) {
    if (inboundCreated) {
      try {
        await request('/api/v1/inbounds/' + id, undefined, 'DELETE')
        ElMessage.error((error instanceof Error ? error.message : '凭据保存失败') + '；已自动清理未完成的入站')
      } catch {
        ElMessage.error((error instanceof Error ? error.message : '凭据保存失败') + '；自动清理失败，请刷新列表并删除该入站')
        await loadNodes()
      }
    } else {
      ElMessage.error(error instanceof Error ? error.message : '保存入站失败')
    }
  } finally { inboundBusy.value = false }
}
function openEntryDialog() {
  const first = inbounds.value.find(item => item.enabled)
  editingEntryId.value = ''
  entryForm.value = { inbound_id: first?.id || '', name: '', endpoint_host: '', endpoint_port: 443 }
  entryDialog.value = true
}
function editEntry(entry: EntryRecord) {
  editingEntryId.value = entry.id
  entryForm.value = { inbound_id: entry.inbound_id, name: entry.name, endpoint_host: entry.endpoint_host, endpoint_port: entry.endpoint_port }
  entryDialog.value = true
}
async function saveEntry() {
  if (entryBusy.value) return
  const inbound = inbounds.value.find(item => item.id === entryForm.value.inbound_id)
  if (!inbound) { ElMessage.error('请先选择有效入站'); return }
  if (!entryForm.value.name.trim() || !entryForm.value.endpoint_host.trim() || !Number.isInteger(Number(entryForm.value.endpoint_port)) || Number(entryForm.value.endpoint_port) < 1 || Number(entryForm.value.endpoint_port) > 65535) {
    ElMessage.error('请填写有效的入口名称、连接域名/IP 和端口')
    return
  }
  entryBusy.value = true
  const editing = Boolean(editingEntryId.value)
  const previous = editing ? entries.value.find(item => item.id === editingEntryId.value) : undefined
  if (editing && !previous) {
    ElMessage.error('入口已不存在，请刷新列表')
    entryBusy.value = false
    return
  }
  const id = editingEntryId.value || crypto.randomUUID()
  let entryCreated = false
  try {
    const fingerprint = previous?.fingerprint || crypto.randomUUID().replace(/-/g, '')
    const template_id = inbound.security === 'reality' ? 'vless-reality-tcp' : 'vless-tls-tcp'
    await request('/api/v1/client-entries', { id, inbound_id: inbound.id, name: entryForm.value.name.trim(), endpoint_host: entryForm.value.endpoint_host.trim(), endpoint_port: Number(entryForm.value.endpoint_port), protocol: inbound.protocol, transport: inbound.transport, security: inbound.security, template_id, fingerprint, enabled: previous?.enabled ?? true, sort_order: previous?.sort_order ?? entries.value.length })
    entryCreated = !editing
    if (!editing) {
      const credential = await request('/api/v1/client-entries/' + id + '/uuid', {})
      let oneTimeUUID = String(credential.uuid || '')
      entryDialog.value = false
      editingEntryId.value = ''
      await loadNodes()
      try {
        await ElMessageBox.alert('VLESS UUID：' + oneTimeUUID, '客户端凭据（仅显示本次）', { confirmButtonText: '我已保存' })
      } catch {
        // Closing the one-time credential dialog does not undo a successful create.
      } finally {
        oneTimeUUID = ''
        credential.uuid = ''
      }
    } else {
      entryDialog.value = false
      editingEntryId.value = ''
      ElMessage.success('客户端入口已更新；运行中的核心不会因此重启')
      await loadNodes()
    }
  } catch (error) {
    if (entryCreated) {
      try {
        await request('/api/v1/client-entries/' + id, undefined, 'DELETE')
        ElMessage.error((error instanceof Error ? error.message : 'UUID 生成失败') + '；已自动清理未完成的入口')
      } catch {
        ElMessage.error((error instanceof Error ? error.message : 'UUID 生成失败') + '；自动清理失败，请刷新列表并删除该入口')
        await loadNodes()
      }
    } else {
      ElMessage.error(error instanceof Error ? error.message : (editing ? '更新入口失败' : '保存入口失败'))
    }
  } finally {
    entryBusy.value = false
  }
}
async function toggleEntry(entry: EntryRecord) {
  try {
    await request('/api/v1/client-entries', {
      id: entry.id,
      inbound_id: entry.inbound_id,
      name: entry.name,
      endpoint_host: entry.endpoint_host,
      endpoint_port: entry.endpoint_port,
      protocol: inbounds.value.find(item => item.id === entry.inbound_id)?.protocol || 'vless',
      transport: inbounds.value.find(item => item.id === entry.inbound_id)?.transport || 'tcp',
      security: entry.security,
      template_id: entry.security === 'reality' ? 'vless-reality-tcp' : 'vless-tls-tcp',
      fingerprint: entry.fingerprint,
      enabled: !entry.enabled,
      sort_order: entry.sort_order,
      category_tags: entry.category_tags || [],
    })
    ElMessage.success(entry.enabled ? '入口已停用，订阅将不再输出该节点' : '入口已启用，订阅将包含该节点')
    await loadNodes()
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '切换入口状态失败')
  }
}
async function deleteEntry(id: string) {
  try {
    await ElMessageBox.confirm('删除后该客户端入口将从订阅中移除，确定继续？', '删除入口', { type: 'warning' })
    await request('/api/v1/client-entries/' + id, undefined, 'DELETE')
    ElMessage.success('入口已删除')
    await loadNodes()
  } catch (error) { if (error !== 'cancel' && error !== 'close') ElMessage.error(error instanceof Error ? error.message : '删除失败') }
}
async function deleteInbound(id: string) {
  try {
    await ElMessageBox.confirm('仅当没有客户端入口引用时才能删除。确定继续？', '删除入站', { type: 'warning' })
    await request('/api/v1/inbounds/' + id, undefined, 'DELETE')
    ElMessage.success('入站已删除')
    await loadNodes()
  } catch (error) { if (error !== 'cancel' && error !== 'close') ElMessage.error(error instanceof Error ? error.message : '删除失败') }
}
async function copyText(value: string) {
  try {
    await navigator.clipboard.writeText(value)
    ElMessage.success('已复制到剪贴板')
  } catch {
    ElMessage.error('复制失败，请手动选择并复制')
  }
}

async function initialize() {
  try {
    const health = await request('/api/health')
    apiStatus.value = health.status === 'ok' ? '运行正常' : '异常'
    const status = await request('/api/auth/status')
    if (!status.initialized) {
      view.value = 'setup'
      return
    }
    try {
      const me = await request('/api/auth/me')
      currentUser.value = me.username
      view.value = 'dashboard'
      startMetricsPolling()
    } catch {
      view.value = 'login'
    }
  } catch {
    apiStatus.value = '未连接'
    view.value = 'login'
  }
}

async function submitAuth() {
  if (busy.value) return
  if (view.value === 'setup' && password.value !== confirmPassword.value) {
    ElMessage.error('两次输入的密码不一致')
    return
  }
  busy.value = true
  try {
    if (view.value === 'setup') {
      await request('/api/auth/setup', { username: username.value, password: password.value })
      ElMessage.success('管理员创建成功，请登录')
      password.value = ''
      confirmPassword.value = ''
      view.value = 'login'
    } else {
      const result = await request('/api/auth/login', { username: username.value, password: password.value })
      currentUser.value = result.username
      password.value = ''
      view.value = 'dashboard'
      startMetricsPolling()
      ElMessage.success('登录成功')
    }
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '操作失败')
  } finally {
    busy.value = false
  }
}

async function logout() {
  if (metricsTimer !== undefined) { window.clearInterval(metricsTimer); metricsTimer = undefined }
  try {
    await request('/api/auth/logout', {})
  } catch {
    // The local view is cleared even if the session has already expired.
  }
  username.value = ''
  password.value = ''
  view.value = 'login'
}

onMounted(initialize)
onUnmounted(() => { if (metricsTimer !== undefined) window.clearInterval(metricsTimer) })
</script>

<template>
  <div v-if="view === 'loading'" class="loading-screen">正在连接 SingBox-Manager…</div>

  <div v-else-if="view === 'setup' || view === 'login'" class="auth-screen">
    <el-card class="auth-card" shadow="never">
      <div class="auth-brand">SingBox<span>Manager</span></div>
      <h1>{{ view === 'setup' ? '初始化管理员' : '管理员登录' }}</h1>
      <p class="auth-desc">{{ view === 'setup' ? '首次使用，请创建唯一的管理员账户。' : '登录以管理你的 sing-box 服务器。' }}</p>
      <el-alert type="warning" :closable="false" show-icon title="主密钥备份提醒" description="服务首次启动会创建 master.key。请立即将该文件离线安全备份，并与数据库备份成套保存；密钥丢失后，已保存的 REALITY/TLS 凭据无法恢复。" />
      <el-form label-position="top" @submit.prevent="submitAuth">
        <el-form-item label="用户名">
          <el-input v-model="username" autocomplete="username" placeholder="3-32 位字母、数字、_ 或 -" />
        </el-form-item>
        <el-form-item label="密码">
          <el-input v-model="password" type="password" show-password :autocomplete="view === 'setup' ? 'new-password' : 'current-password'" placeholder="至少 12 位" @keyup.enter="submitAuth" />
        </el-form-item>
        <el-form-item v-if="view === 'setup'" label="确认密码">
          <el-input v-model="confirmPassword" type="password" show-password autocomplete="new-password" placeholder="再次输入密码" @keyup.enter="submitAuth" />
        </el-form-item>
        <el-button type="primary" class="auth-submit" :loading="busy" @click="submitAuth">
          {{ view === 'setup' ? '创建管理员' : '登录' }}
        </el-button>
      </el-form>
      <div class="auth-foot">API 状态：{{ apiStatus }} · {{ version }}</div>
    </el-card>
  </div>

  <el-container v-else class="layout">
    <el-aside width="220px" class="sidebar">
      <div class="brand">SingBox<span>Manager</span></div>
      <el-menu :default-active="activePage" class="menu" @select="handlePageSelect">
        <el-menu-item index="overview">总览</el-menu-item>
        <el-menu-item index="nodes">节点管理</el-menu-item>\n        <el-menu-item index="generator">自动入口生成器</el-menu-item>
        <el-menu-item index="subscriptions">订阅管理</el-menu-item>
        <el-menu-item index="traffic" disabled>流量统计（开发中）</el-menu-item>
        <el-menu-item index="settings" disabled>系统设置（开发中）</el-menu-item>
      </el-menu>
      <div class="sidebar-foot">个人服务器管理面板</div>
    </el-aside>
    <el-container>
      <el-header class="topbar">
        <span>控制台 / {{ activePage === 'overview' ? '总览' : activePage === 'nodes' ? '节点管理' : activePage === 'generator' ? '自动入口生成器' : '订阅管理' }}</span>
        <div class="top-actions">
          <el-tag type="info" effect="plain">版本 {{ version }}</el-tag>
          <span class="user-label">{{ currentUser }}</span>
          <el-button text @click="logout">退出</el-button>
        </div>
      </el-header>
      <el-main class="content">
        <template v-if="activePage === 'overview'">
        <div class="page-heading">
          <div><h1>服务器总览</h1><p>管理 sing-box 服务与服务器运行状态</p></div>
          <el-tag :type="apiStatus === '运行正常' ? 'success' : 'warning'">{{ apiStatus }}</el-tag>
        </div>
        <el-row :gutter="16">
          <el-col :xs="24" :sm="12" :lg="6">
            <el-card shadow="never" class="metric">
              <div class="metric-label">CPU 使用率</div><div class="metric-value">{{ metrics.cpu_percent === undefined ? '—' : metrics.cpu_percent + '%' }}</div>
              <div class="metric-note">{{ metrics.load_average ? '负载 ' + metrics.load_average.join(' / ') : '系统处理器' }}</div>
            </el-card>
          </el-col>
          <el-col :xs="24" :sm="12" :lg="6">
            <el-card shadow="never" class="metric">
              <div class="metric-label">内存使用率</div><div class="metric-value">{{ metrics.memory ? metrics.memory.used_percent + '%' : '—' }}</div>
              <div class="metric-note">{{ metrics.memory ? formatBytes(metrics.memory.used_bytes) + ' / ' + formatBytes(metrics.memory.total_bytes) : '等待采集' }}</div>
            </el-card>
          </el-col>
          <el-col :xs="24" :sm="12" :lg="6">
            <el-card shadow="never" class="metric">
              <div class="metric-label">磁盘使用率</div><div class="metric-value">{{ metrics.disk ? metrics.disk.used_percent + '%' : '—' }}</div>
              <div class="metric-note">{{ metrics.disk ? formatBytes(metrics.disk.used_bytes) + ' / ' + formatBytes(metrics.disk.total_bytes) : '根分区 /' }}</div>
            </el-card>
          </el-col>
          <el-col :xs="24" :sm="12" :lg="6">
            <el-card shadow="never" class="metric">
              <div class="metric-label">运行时间</div><div class="metric-value">{{ metrics.uptime_seconds === undefined ? '—' : (metrics.uptime_seconds / 86400).toFixed(1) + ' 天' }}</div>
              <div class="metric-note">{{ metrics.hostname || '主机运行状态' }}</div>
            </el-card>
          </el-col>
          <el-col :xs="24" :sm="12" :lg="6">
            <el-card shadow="never" class="metric">
              <div class="metric-label">网络接收速度</div><div class="metric-value">{{ metrics.network ? formatBytes(networkRates.rxBytesPerSecond) + '/s' : '—' }}</div>
              <div class="metric-note">累计 {{ metrics.network ? formatBytes(metrics.network.rx_bytes_total) : '—' }} · 主机网卡</div>
            </el-card>
          </el-col>
          <el-col :xs="24" :sm="12" :lg="6">
            <el-card shadow="never" class="metric">
              <div class="metric-label">网络发送速度</div><div class="metric-value">{{ metrics.network ? formatBytes(networkRates.txBytesPerSecond) + '/s' : '—' }}</div>
              <div class="metric-note">累计 {{ metrics.network ? formatBytes(metrics.network.tx_bytes_total) : '—' }} · 主机网卡</div>
            </el-card>
          </el-col>
          <el-col :xs="24" :sm="12" :lg="6">
            <el-card shadow="never" class="metric">
              <div class="metric-label">面板 API</div><div class="metric-value">{{ apiStatus }}</div>
              <div class="metric-note">Go 后端连接状态</div>
            </el-card>
          </el-col>
          <el-col :xs="24" :sm="12" :lg="6">
            <el-card shadow="never" class="metric">
              <div class="metric-label">sing-box</div><div class="metric-value" :class="{ muted: !singBoxStatus.installed }">{{ singBoxStatus.installed ? '已安装' : '未检测到' }}</div>
              <div class="metric-note">{{ singBoxStatus.version || singBoxStatus.message || 'sing-box binary' }}<br>系统服务：{{ singBoxStatus.service }}<br>管理器核心：{{ singBoxStatus.managed_service || '未知' }}</div>
            </el-card>
          </el-col>
        </el-row>
        <el-card shadow="never" class="notice">
          <template #header>安全提示</template>
          当前版本已启用管理员登录。部署时请保持后端仅监听 127.0.0.1，并通过 HTTPS 反向代理访问。网络速度根据主机网卡累计计数计算，不代表 sing-box 节点流量。sing-box 检测和配置检查为只读操作，不会启动、停止或修改现有服务。
        </el-card>
        <div class="action-row"><el-button type="primary" plain :loading="checkingConfig" :disabled="!singBoxStatus.installed || !singBoxStatus.config" @click="checkSingBoxConfig">检查系统 sing-box 配置</el-button><span class="action-note">{{ singBoxStatus.config || '未发现系统默认配置文件' }}</span></div>
        <div class="action-row"><el-button type="primary" plain :loading="checkingConfig" :disabled="!singBoxStatus.installed || !singBoxStatus.managed_config" @click="checkManagedSingBoxConfig">检查管理器专属配置</el-button><span class="action-note">{{ singBoxStatus.managed_config || '未发现 /etc/singbox-manager/sing-box.json' }}</span></div>

        </template>

        <template v-else-if="activePage === 'generator'">
          <div class="page-heading"><div><h1>自动入口生成器</h1><p>按模板和分类额度生成真实关联的 VLESS 客户端入口</p></div><el-button @click="loadGenerator">刷新设置</el-button></div>
          <el-card shadow="never" class="notice">
            <template #header>生成规则与额度</template>
            <el-form label-position="top">
              <el-form-item><el-checkbox v-model="generatorSettings.enabled">启用自动入口生成器</el-checkbox></el-form-item>
              <el-row :gutter="12">
                <el-col :xs="12" :sm="6"><el-form-item label="全局上限"><el-input-number v-model="generatorSettings.global_limit" :min="0" :max="1000" /></el-form-item></el-col>
                <el-col :xs="12" :sm="6"><el-form-item label="REALITY 上限"><el-input-number v-model="generatorSettings.reality_limit" :min="0" :max="1000" /></el-form-item></el-col>
                <el-col :xs="12" :sm="6"><el-form-item label="CDN 上限"><el-input-number v-model="generatorSettings.cdn_limit" :min="0" :max="1000" /></el-form-item></el-col>
                <el-col :xs="12" :sm="6"><el-form-item label="TLS 上限"><el-input-number v-model="generatorSettings.tls_limit" :min="0" :max="1000" /></el-form-item></el-col>
              </el-row>
              <el-button :loading="generatorSettingsBusy" @click="saveGeneratorSettings">保存额度设置</el-button>
            </el-form>
          </el-card>
          <el-card shadow="never" class="notice">
            <template #header>添加候选入口</template>
            <el-form label-position="top">
              <el-form-item label="真实服务端入站"><el-select v-model="generatorCandidate.inbound_id" style="width:100%"><el-option v-for="item in inbounds.filter(value => value.enabled)" :key="item.id" :label="item.name + ' · ' + item.security" :value="item.id" /></el-select></el-form-item>
              <el-row :gutter="12">
                <el-col :xs="24" :sm="12"><el-form-item label="入口名称"><el-input v-model="generatorCandidate.name" placeholder="例如：主域名入口" /></el-form-item></el-col>
                <el-col :xs="24" :sm="12"><el-form-item label="连接域名/IP"><el-input v-model="generatorCandidate.endpoint_host" placeholder="proxy.example.com" /></el-form-item></el-col>
                <el-col :xs="12" :sm="8"><el-form-item label="端口"><el-input-number v-model="generatorCandidate.endpoint_port" :min="1" :max="65535" /></el-form-item></el-col>
                <el-col :xs="12" :sm="8"><el-form-item label="优先级"><el-input-number v-model="generatorCandidate.priority" :min="-1000" :max="1000" /></el-form-item></el-col>
              </el-row>
              <el-alert type="info" :closable="false" title="当前生成器支持 REALITY/TLS TCP。CDN 候选在真实回源/中继路径验证完成前会被拒绝，不会生成虚假入口。" />
              <div class="action-row"><el-button type="primary" :loading="generatorBusy" :disabled="!generatorCandidate.inbound_id || !generatorCandidate.endpoint_host.trim()" @click="previewGenerator">预览生成计划</el-button></div>
            </el-form>
          </el-card>
          <el-card v-if="generatorPlan" shadow="never" class="notice">
            <template #header>预览结果</template>
            <el-row :gutter="12">
              <el-col :span="8"><div class="metric-label">可创建</div><div class="metric-value">{{ generatorPlan.plan.accepted.length }}</div></el-col>
              <el-col :span="8"><div class="metric-label">跳过</div><div class="metric-value">{{ generatorPlan.plan.skipped.length }}</div></el-col>
              <el-col :span="8"><div class="metric-label">剩余全局额度</div><div class="metric-value">{{ generatorPlan.plan.global_remaining }}</div></el-col>
            </el-row>
            <el-table :data="[...generatorPlan.plan.accepted, ...generatorPlan.plan.skipped, ...generatorPlan.plan.unchanged]" empty-text="无候选结果">
              <el-table-column prop="entry.name" label="入口" min-width="150" />
              <el-table-column prop="action" label="动作" width="100" />
              <el-table-column prop="reason" label="原因" min-width="180" />
            </el-table>
            <p class="action-note">计划摘要：{{ generatorPlan.plan_sha256 }}</p>
            <el-button type="primary" :disabled="generatorPlan.plan.accepted.length === 0" :loading="generatorBusy" @click="applyGeneratorPlan">确认并创建入口</el-button>
          </el-card>
        </template>
        <template v-else-if="activePage === 'subscriptions'">
          <div class="page-heading">
            <div><h1>订阅管理</h1><p>创建 V2Ray Base64 与 Mihomo YAML 远程订阅链接</p></div>
            <el-button @click="loadSubscriptions" :loading="subscriptionsLoading">刷新</el-button>
          </div>
          <el-card shadow="never" class="notice">
            <template #header>创建订阅</template>
            <el-form inline @submit.prevent="createSubscription">
              <el-form-item label="订阅名称"><el-input v-model="subscriptionName" maxlength="48" placeholder="例如：手机 / Mihomo" /></el-form-item>
              <el-form-item label="格式">
                <el-select v-model="subscriptionFormat" style="width: 190px">
                  <el-option label="V2Ray / V2RayN（Base64）" value="v2ray-base64" />
                  <el-option label="Clash / Mihomo（YAML）" value="clash-yaml" />
                </el-select>
              </el-form-item>
              <el-form-item><el-button type="primary" :loading="subscriptionBusy" :disabled="!subscriptionName.trim()" @click="createSubscription">创建订阅</el-button></el-form-item>
            </el-form>
            <el-alert v-if="issuedToken" type="success" :closable="true" show-icon title="新订阅密钥只显示一次，请立即复制保存；关闭此提示后将清除页面中的密钥。" @close="clearIssuedCredentials">
              <template #default>
                <div class="issued-link"><div><strong>远程订阅地址</strong><el-input :model-value="issuedURL" readonly /></div><el-button @click="copyText(issuedURL)">复制链接</el-button></div>
                <div class="issued-link"><div><strong>订阅密钥</strong><el-input :model-value="issuedToken" readonly /></div><el-button @click="copyText(issuedToken)">复制密钥</el-button></div>
              </template>
            </el-alert>
          </el-card>
          <el-dialog v-model="selectionDialog" title="订阅节点范围与排序" width="620px" destroy-on-close>
            <template v-if="selectionTarget">
              <el-radio-group v-model="selectionMode">
                <el-radio value="all">动态包含全部启用节点</el-radio>
                <el-radio value="selected">仅包含指定节点</el-radio>
              </el-radio-group>
              <template v-if="selectionMode === 'selected'">
                <el-checkbox-group v-model="selectionDraft" class="selection-checks">
                  <div v-for="entry in entries.filter(item => item.enabled || selectionDraft.includes(item.id))" :key="entry.id" class="selection-entry">
                    <el-checkbox :value="entry.id">{{ entry.name }} · {{ entry.endpoint_host }}:{{ entry.endpoint_port }}{{ entry.enabled ? "" : " · 已停用（不会输出，重新启用后恢复）" }}</el-checkbox>
                  </div>
                </el-checkbox-group>
                <div class="selection-order">
                  <strong>订阅输出顺序</strong>
                  <p v-if="selectionDraft.length === 0" class="action-note">尚未选择节点；保存后该订阅不会输出任何节点。</p>
                  <div v-for="(id, index) in selectionDraft" :key="id" class="selection-entry">
                    <div class="selection-alias"><span>{{ index + 1 }}. {{ entries.find(item => item.id === id)?.name || id }}</span><el-input v-model="selectionNames[id]" size="small" maxlength="64" clearable placeholder="订阅显示名称（留空使用原名称）" /></div>
                    <span>
                      <el-button link :disabled="index === 0" @click="moveSelectedEntry(id, -1)">上移</el-button>
                      <el-button link :disabled="index === selectionDraft.length - 1" @click="moveSelectedEntry(id, 1)">下移</el-button>
                    </span>
                  </div>
                </div>
              </template>
            </template>
            <template #footer>
              <el-button @click="selectionDialog = false">取消</el-button>
              <el-button type="primary" :loading="selectionBusy" @click="saveSubscriptionSelection">保存</el-button>
            </template>
          </el-dialog>
          <el-card shadow="never" class="notice">
            <template #header>已创建的订阅</template>
            <el-table :data="subscriptions" v-loading="subscriptionsLoading" empty-text="尚未创建订阅">
              <el-table-column prop="name" label="名称" min-width="140" />
              <el-table-column label="格式" min-width="170"><template #default="scope">{{ scope.row.format === 'v2ray-base64' ? 'V2Ray Base64' : 'Mihomo YAML' }}</template></el-table-column>
              <el-table-column label="状态" width="90"><template #default="scope"><el-tag :type="scope.row.enabled ? 'success' : 'info'">{{ scope.row.enabled ? '启用' : '已撤销' }}</el-tag></template></el-table-column>
              <el-table-column label="过期时间" min-width="180"><template #default="scope">{{ scope.row.expires_at || '永不过期' }}</template></el-table-column>
              <el-table-column label="操作" min-width="190" fixed="right">
                <template #default="scope">
                  <el-button link type="primary" :disabled="!scope.row.enabled" @click="openSubscriptionSelection(scope.row)">节点范围</el-button>
                  <el-button link type="primary" :disabled="!scope.row.enabled" @click="rotateSubscription(scope.row.id)">轮换链接</el-button>
                  <el-button link type="danger" :disabled="!scope.row.enabled" @click="revokeSubscription(scope.row.id)">撤销</el-button>
                </template>
              </el-table-column>
            </el-table>
            <p class="action-note">数据库只保存订阅密钥摘要。轮换后旧链接立即失效；撤销后无法恢复。建议在 Caddy 等反向代理访问日志中对 /sub/ 路径脱敏。</p>
          </el-card>
        </template>
        <template v-else-if="activePage === 'nodes'">
          <div class="page-heading"><div><h1>节点管理</h1><p>查看真实服务端入站与客户端连接入口</p></div><div class="action-row"><el-button @click="loadNodes" :loading="nodesLoading">刷新</el-button><el-button type="primary" @click="previewManagedConfig" :loading="managedBusy">预览运行配置</el-button></div></div>
          <el-card v-if="managedPreview" shadow="never" class="notice">
            <template #header>sing-box 配置预览</template>
            <el-alert :type="managedPreview.valid ? 'success' : 'error'" :closable="false" :title="managedPreview.valid ? '候选配置通过 sing-box 校验' : '配置校验未通过'" />
            <p>入站：{{ managedPreview.inbound_count }} · 客户端：{{ managedPreview.client_count }} · 配置大小：{{ managedPreview.config_bytes }} bytes</p>
            <p class="action-note">候选 SHA-256：{{ managedPreview.config_sha256 }}</p>
            <p class="action-note">当前配置 SHA-256：{{ managedPreview.active_config_sha256 || '未检测到可替换的初始配置文件' }}</p>
            <el-button type="primary" :disabled="!managedPreview.apply_ready || !managedPreview.valid" :loading="managedBusy" @click="applyManagedConfig">确认应用并重启专用核心</el-button>
            <p class="action-note">应用前再次比对预览摘要；事务执行校验、备份、原子替换、健康检查，失败自动回滚。</p>
          </el-card>
          <el-card shadow="never" class="notice">
            <template #header><div class="card-heading"><span>服务端入站（{{ inbounds.length }}）</span><el-button type="primary" size="small" @click="openInboundDialog">新增入站</el-button></div></template>
            <el-table :data="inbounds" v-loading="nodesLoading" empty-text="尚未创建入站">
              <el-table-column prop="name" label="名称" min-width="130" />
              <el-table-column prop="protocol" label="协议" width="90" />
              <el-table-column prop="security" label="安全层" width="110" />
              <el-table-column label="操作" min-width="190" fixed="right"><template #default="scope"><el-button link type="primary" @click="editInbound(scope.row)">编辑</el-button><el-button link :type="scope.row.enabled ? 'warning' : 'success'" @click="toggleInbound(scope.row)">{{ scope.row.enabled ? '停用' : '启用' }}</el-button><el-button link type="danger" @click="deleteInbound(scope.row.id)">删除</el-button></template></el-table-column>
              <el-table-column label="监听地址" min-width="180"><template #default="scope">{{ scope.row.listen_address }}:{{ scope.row.listen_port }}</template></el-table-column>
              <el-table-column label="状态" width="90"><template #default="scope"><el-tag :type="scope.row.enabled ? 'success' : 'info'">{{ scope.row.enabled ? '启用' : '停用' }}</el-tag></template></el-table-column>
            </el-table>
          </el-card>
          <el-card shadow="never" class="notice">
            <template #header><div class="card-heading"><span>客户端入口（{{ entries.length }}）</span><el-button type="primary" size="small" :disabled="!inbounds.some(item => item.enabled)" @click="openEntryDialog">新增入口</el-button></div></template>
            <el-table :data="entries" v-loading="nodesLoading" empty-text="尚未创建客户端入口">
              <el-table-column prop="name" label="名称" min-width="130" />
              <el-table-column prop="endpoint_host" label="连接域名/IP" min-width="180" />
              <el-table-column prop="endpoint_port" label="端口" width="90" />
              <el-table-column prop="security" label="安全层" width="100" />
              <el-table-column prop="inbound_id" label="关联入站" min-width="130" />
              <el-table-column label="操作" min-width="190" fixed="right"><template #default="scope"><el-button link type="primary" @click="editEntry(scope.row)">编辑</el-button><el-button link :type="scope.row.enabled ? 'warning' : 'success'" @click="toggleEntry(scope.row)">{{ scope.row.enabled ? '停用' : '启用' }}</el-button><el-button link type="danger" @click="deleteEntry(scope.row.id)">删除</el-button></template></el-table-column>
              <el-table-column label="状态" width="90"><template #default="scope"><el-tag :type="scope.row.enabled ? 'success' : 'info'">{{ scope.row.enabled ? '启用' : '停用' }}</el-tag></template></el-table-column>
            </el-table>
            <p class="action-note">支持创建和删除 VLESS TCP REALITY/TLS 入站与客户端入口。配置变更后需预览并显式应用，才会影响运行中的 sing-box。</p>
          </el-card>
        </template>
      </el-main>
    </el-container>
  </el-container>

  <el-dialog v-model="inboundDialog" :title="editingInboundId ? '编辑 VLESS 服务端入站' : '新增 VLESS 服务端入站'" width="min(620px, 94vw)" destroy-on-close>
    <el-alert type="warning" :closable="false" show-icon title="凭据操作前请确认主密钥已备份" description="master.key 用于加密保存 REALITY/TLS 凭据。请先确认它已离线备份；不要只备份数据库，也不要把密钥提交到 Git 或放入公开网盘。" />
    <el-form label-position="top">
      <el-form-item label="入站名称"><el-input v-model="inboundForm.name" maxlength="64" placeholder="例如：VLESS-REALITY" /></el-form-item>
      <el-form-item label="安全层"><el-radio-group v-model="inboundForm.security" :disabled="Boolean(editingInboundId)"><el-radio-button value="reality">REALITY</el-radio-button><el-radio-button value="tls">TLS</el-radio-button></el-radio-group></el-form-item>
      <el-row :gutter="12">
        <el-col :span="14"><el-form-item label="监听 IP"><el-input v-model="inboundForm.listen_address" /></el-form-item></el-col>
        <el-col :span="10"><el-form-item label="监听端口"><el-input-number v-model="inboundForm.listen_port" :min="1" :max="65535" style="width:100%" /></el-form-item></el-col>
      </el-row>
      <el-form-item><el-checkbox v-model="inboundForm.ipv6_only" :disabled="!inboundForm.listen_address.includes(':')">IPv6 仅监听（IPv6Only）</el-checkbox></el-form-item>
      <template v-if="!editingInboundId && inboundForm.security === 'reality'">
        <el-form-item label="REALITY 握手域名"><el-input v-model="inboundForm.handshake_server" placeholder="例如：www.microsoft.com" /></el-form-item>
        <el-form-item label="握手端口"><el-input-number v-model="inboundForm.handshake_port" :min="1" :max="65535" /></el-form-item>
      </template>
      <template v-else-if="!editingInboundId">
        <el-form-item label="证书 PEM"><el-input v-model="inboundForm.certificate_pem" type="textarea" :rows="4" placeholder="-----BEGIN CERTIFICATE-----" /></el-form-item>
        <el-form-item label="私钥 PEM"><el-input v-model="inboundForm.private_key_pem" type="textarea" :rows="4" placeholder="-----BEGIN PRIVATE KEY-----" /></el-form-item>
      </template>
      <el-form-item><el-checkbox v-model="inboundForm.enabled">{{ editingInboundId ? "启用入站（保存后需预览并应用）" : "启用入站（保存时检查系统端口冲突）" }}</el-checkbox></el-form-item>
      <el-alert v-if="editingInboundId" type="info" :closable="false" title="编辑仅修改入站资料，不会读取或更换已保存的密钥/证书。保存后需预览并应用配置。" />
    </el-form>
    <template #footer><el-button @click="inboundDialog=false">取消</el-button><el-button type="primary" :loading="inboundBusy" :disabled="!inboundForm.name.trim()" @click="saveInbound">{{ editingInboundId ? '保存修改' : '保存入站' }}</el-button></template>
  </el-dialog>
  <el-dialog v-model="entryDialog" :title="editingEntryId ? '编辑客户端入口' : '新增客户端入口'" width="min(560px, 94vw)" destroy-on-close>
    <el-form label-position="top">
      <el-form-item label="关联服务端入站"><el-select v-model="entryForm.inbound_id" :disabled="Boolean(editingEntryId)" style="width:100%"><el-option v-for="item in inbounds.filter(value => value.enabled)" :key="item.id" :label="item.name + ' · ' + item.security" :value="item.id" /></el-select></el-form-item>
      <el-form-item label="入口名称"><el-input v-model="entryForm.name" placeholder="例如：主域名入口" /></el-form-item>
      <el-form-item label="客户端连接域名/IP"><el-input v-model="entryForm.endpoint_host" placeholder="例如：proxy.example.com" /></el-form-item>
      <el-form-item label="客户端连接端口"><el-input-number v-model="entryForm.endpoint_port" :min="1" :max="65535" /></el-form-item>
      <el-alert type="info" :closable="false" :title="editingEntryId ? '编辑时不允许更换关联入站；更换协议或安全层需新建入口。' : '保存后自动生成 VLESS UUID。UUID 只显示一次，请立即保存。'" />
    </el-form>
    <template #footer><el-button @click="entryDialog=false">取消</el-button><el-button type="primary" :loading="entryBusy" :disabled="!entryForm.inbound_id || !entryForm.name.trim() || !entryForm.endpoint_host.trim()" @click="saveEntry">{{ editingEntryId ? '保存修改' : '创建入口并生成 UUID' }}</el-button></template>
  </el-dialog>
</template>
type Request = (path: string, body?: unknown, method?: string) => Promise<any>

const inboundDefaults = () => ({ config_version: 0, name: '', security: 'reality', listen_address: '0.0.0.0', listen_port: 443, ipv6_only: false, enabled: true, handshake_server: 'www.microsoft.com', handshake_port: 443, certificate_pem: '', private_key_pem: '' })

export function useNodes(request: Request) {
  const inbounds = ref<InboundRecord[]>([])
  const entries = ref<EntryRecord[]>([])
  const nodesLoading = ref(false)
  const inboundDialog = ref(false)
  const inboundBusy = ref(false)
  const editingInboundId = ref('')
  const inboundForm = ref(inboundDefaults())
  const entryDialog = ref(false)
  const entryBusy = ref(false)
  const editingEntryId = ref('')
  const entryForm = ref({ inbound_id: '', name: '', endpoint_host: '', endpoint_port: 443 })

async function loadNodes() {
  nodesLoading.value = true
  try {
    const [inboundResult, entryResult] = await Promise.all([
      request('/api/v1/inbounds'),
      request('/api/v1/client-entries'),
    ])
    inbounds.value = inboundResult.items || []
    entries.value = entryResult.items || []
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '节点列表加载失败')
  } finally {
    nodesLoading.value = false
  }
}


function openInboundDialog() {
  editingInboundId.value = ''
  inboundForm.value = { config_version: 0, name: '', security: 'reality', listen_address: '0.0.0.0', listen_port: 443, ipv6_only: false, enabled: true, handshake_server: 'www.microsoft.com', handshake_port: 443, certificate_pem: '', private_key_pem: '' }
  inboundDialog.value = true
}
function editInbound(inbound: InboundRecord) {
  editingInboundId.value = inbound.id
  inboundForm.value = { config_version: inbound.config_version, name: inbound.name, security: inbound.security, listen_address: inbound.listen_address, listen_port: inbound.listen_port, ipv6_only: inbound.ipv6_only, enabled: inbound.enabled, handshake_server: '', handshake_port: 443, certificate_pem: '', private_key_pem: '' }
  inboundDialog.value = true
}
async function toggleInbound(inbound: InboundRecord) {
  if (inboundBusy.value) return
  try {
    await ElMessageBox.confirm('这只会修改数据库中的目标状态；运行中的核心不会立即变化。请随后执行配置预览并显式应用。继续？', inbound.enabled ? '停用入站' : '启用入站', { type: 'warning' })
    inboundBusy.value = true
    await request('/api/v1/inbounds', { id: inbound.id, expected_config_version: inbound.config_version, name: inbound.name, protocol: inbound.protocol, transport: inbound.transport, security: inbound.security, listen_address: inbound.listen_address, listen_port: inbound.listen_port, ipv6_only: inbound.ipv6_only, enabled: !inbound.enabled })
    ElMessage.success('入站目标状态已保存；请预览并应用配置后才会影响运行中的核心')
    await loadNodes()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') ElMessage.error(error instanceof Error ? error.message : '切换入站状态失败')
  } finally { inboundBusy.value = false }
}
async function saveInbound() {
  if (inboundBusy.value) return
  const form = inboundForm.value
  if (!form.name.trim() || !form.listen_address.trim() || !Number.isInteger(Number(form.listen_port)) || Number(form.listen_port) < 1 || Number(form.listen_port) > 65535) {
    ElMessage.error('请填写有效的入站名称、监听地址和端口')
    return
  }
  if (!editingInboundId.value && form.security === 'reality' && (!form.handshake_server.trim() || !Number.isInteger(Number(form.handshake_port)) || Number(form.handshake_port) < 1 || Number(form.handshake_port) > 65535)) {
    ElMessage.error('请填写有效的 REALITY 握手域名和端口')
    return
  }
  if (!editingInboundId.value && form.security === 'tls' && (!form.certificate_pem.trim() || !form.private_key_pem.trim())) {
    ElMessage.error('TLS 入站必须同时提供 PEM 证书和私钥，避免创建不可用入站')
    return
  }
  inboundBusy.value = true
  const editing = Boolean(editingInboundId.value)
  const id = editingInboundId.value || crypto.randomUUID()
  let inboundCreated = false
  try {
    await request('/api/v1/inbounds', { id, expected_config_version: form.config_version, name: form.name.trim(), protocol: 'vless', transport: 'tcp', security: form.security, listen_address: form.listen_address.trim(), listen_port: Number(form.listen_port), ipv6_only: form.ipv6_only, enabled: form.enabled })
    inboundCreated = !editing
    if (!editing && form.security === 'reality') {
      await request('/api/v1/inbounds/' + id + '/reality/credentials', { handshake_server: form.handshake_server.trim(), handshake_port: Number(form.handshake_port) })
    } else if (!editing) {
      await request('/api/v1/inbounds/' + id + '/tls/certificate', { certificate_pem: form.certificate_pem, private_key_pem: form.private_key_pem })
    }
    inboundDialog.value = false
    editingInboundId.value = ''
    ElMessage.success(editing ? '入站资料已更新；请预览并应用配置后才会影响运行中的核心' : '服务端入站及安全凭据已保存；请预览并应用配置')
    await loadNodes()
  } catch (error) {
    if (inboundCreated) {
      try {
        await request('/api/v1/inbounds/' + id, undefined, 'DELETE')
        ElMessage.error((error instanceof Error ? error.message : '凭据保存失败') + '；已自动清理未完成的入站')
      } catch {
        ElMessage.error((error instanceof Error ? error.message : '凭据保存失败') + '；自动清理失败，请刷新列表并删除该入站')
        await loadNodes()
      }
    } else {
      ElMessage.error(error instanceof Error ? error.message : '保存入站失败')
    }
  } finally { inboundBusy.value = false }
}
function openEntryDialog() {
  const first = inbounds.value.find(item => item.enabled)
  editingEntryId.value = ''
  entryForm.value = { inbound_id: first?.id || '', name: '', endpoint_host: '', endpoint_port: 443 }
  entryDialog.value = true
}
function editEntry(entry: EntryRecord) {
  editingEntryId.value = entry.id
  entryForm.value = { inbound_id: entry.inbound_id, name: entry.name, endpoint_host: entry.endpoint_host, endpoint_port: entry.endpoint_port }
  entryDialog.value = true
}
async function saveEntry() {
  if (entryBusy.value) return
  const inbound = inbounds.value.find(item => item.id === entryForm.value.inbound_id)
  if (!inbound) { ElMessage.error('请先选择有效入站'); return }
  if (!entryForm.value.name.trim() || !entryForm.value.endpoint_host.trim() || !Number.isInteger(Number(entryForm.value.endpoint_port)) || Number(entryForm.value.endpoint_port) < 1 || Number(entryForm.value.endpoint_port) > 65535) {
    ElMessage.error('请填写有效的入口名称、连接域名/IP 和端口')
    return
  }
  entryBusy.value = true
  const editing = Boolean(editingEntryId.value)
  const previous = editing ? entries.value.find(item => item.id === editingEntryId.value) : undefined
  if (editing && !previous) {
    ElMessage.error('入口已不存在，请刷新列表')
    entryBusy.value = false
    return
  }
  const id = editingEntryId.value || crypto.randomUUID()
  let entryCreated = false
  try {
    const fingerprint = previous?.fingerprint || crypto.randomUUID().replace(/-/g, '')
    const template_id = inbound.security === 'reality' ? 'vless-reality-tcp' : 'vless-tls-tcp'
    await request('/api/v1/client-entries', { id, inbound_id: inbound.id, name: entryForm.value.name.trim(), endpoint_host: entryForm.value.endpoint_host.trim(), endpoint_port: Number(entryForm.value.endpoint_port), protocol: inbound.protocol, transport: inbound.transport, security: inbound.security, template_id, fingerprint, enabled: previous?.enabled ?? true, sort_order: previous?.sort_order ?? entries.value.length })
    entryCreated = !editing
    if (!editing) {
      const credential = await request('/api/v1/client-entries/' + id + '/uuid', {})
      let oneTimeUUID = String(credential.uuid || '')
      entryDialog.value = false
      editingEntryId.value = ''
      await loadNodes()
      try {
        await ElMessageBox.alert('VLESS UUID：' + oneTimeUUID, '客户端凭据（仅显示本次）', { confirmButtonText: '我已保存' })
      } catch {
        // Closing the one-time credential dialog does not undo a successful create.
      } finally {
        oneTimeUUID = ''
        credential.uuid = ''
      }
    } else {
      entryDialog.value = false
      editingEntryId.value = ''
      ElMessage.success('客户端入口已更新；运行中的核心不会因此重启')
      await loadNodes()
    }
  } catch (error) {
    if (entryCreated) {
      try {
        await request('/api/v1/client-entries/' + id, undefined, 'DELETE')
        ElMessage.error((error instanceof Error ? error.message : 'UUID 生成失败') + '；已自动清理未完成的入口')
      } catch {
        ElMessage.error((error instanceof Error ? error.message : 'UUID 生成失败') + '；自动清理失败，请刷新列表并删除该入口')
        await loadNodes()
      }
    } else {
      ElMessage.error(error instanceof Error ? error.message : (editing ? '更新入口失败' : '保存入口失败'))
    }
  } finally {
    entryBusy.value = false
  }
}
async function toggleEntry(entry: EntryRecord) {
  try {
    await request('/api/v1/client-entries', {
      id: entry.id,
      inbound_id: entry.inbound_id,
      name: entry.name,
      endpoint_host: entry.endpoint_host,
      endpoint_port: entry.endpoint_port,
      protocol: inbounds.value.find(item => item.id === entry.inbound_id)?.protocol || 'vless',
      transport: inbounds.value.find(item => item.id === entry.inbound_id)?.transport || 'tcp',
      security: entry.security,
      template_id: entry.security === 'reality' ? 'vless-reality-tcp' : 'vless-tls-tcp',
      fingerprint: entry.fingerprint,
      enabled: !entry.enabled,
      sort_order: entry.sort_order,
      category_tags: entry.category_tags || [],
    })
    ElMessage.success(entry.enabled ? '入口已停用，订阅将不再输出该节点' : '入口已启用，订阅将包含该节点')
    await loadNodes()
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '切换入口状态失败')
  }
}
async function deleteEntry(id: string) {
  try {
    await ElMessageBox.confirm('删除后该客户端入口将从订阅中移除，确定继续？', '删除入口', { type: 'warning' })
    await request('/api/v1/client-entries/' + id, undefined, 'DELETE')
    ElMessage.success('入口已删除')
    await loadNodes()
  } catch (error) { if (error !== 'cancel' && error !== 'close') ElMessage.error(error instanceof Error ? error.message : '删除失败') }
}
async function deleteInbound(id: string) {
  try {
    await ElMessageBox.confirm('仅当没有客户端入口引用时才能删除。确定继续？', '删除入站', { type: 'warning' })
    await request('/api/v1/inbounds/' + id, undefined, 'DELETE')
    ElMessage.success('入站已删除')
    await loadNodes()
  } catch (error) { if (error !== 'cancel' && error !== 'close') ElMessage.error(error instanceof Error ? error.message : '删除失败') }
}

  return {
    inbounds, entries, nodesLoading, inboundDialog, inboundBusy,
    editingInboundId, inboundForm, entryDialog, entryBusy, editingEntryId,
    entryForm, loadNodes, openInboundDialog, editInbound, toggleInbound,
    saveInbound, openEntryDialog, editEntry, saveEntry, toggleEntry,
    deleteEntry, deleteInbound,
  }
}
