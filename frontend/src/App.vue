<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useSubscriptions } from './composables/useSubscriptions'
import { useEntryGenerator } from './composables/useEntryGenerator'
import { useNodes } from './composables/useNodes'
import SubscriptionPage from './components/SubscriptionPage.vue'
import NodeManagementPage from './components/NodeManagementPage.vue'
import EntryGeneratorPage from './components/EntryGeneratorPage.vue'

type ViewState = 'loading' | 'setup' | 'login' | 'dashboard'
type PageState = 'overview' | 'nodes' | 'subscriptions' | 'generator'
const view = ref<ViewState>('loading')
const activePage = ref<PageState>('overview')
const apiStatus = ref('检查中')
const username = ref('')
const password = ref('')
const confirmPassword = ref('')
const busy = ref(false)
const currentUser = ref('管理员')
const version = '0.1.0-dev'
interface SystemMetrics {
  cpu_percent?: number
  memory?: { total_bytes: number; used_bytes: number; used_percent: number }
  disk?: { total_bytes: number; used_bytes: number; used_percent: number; mount: string }
  network?: { rx_bytes_total: number; tx_bytes_total: number; scope: string }
  uptime_seconds?: number
  load_average?: string[]
  hostname?: string
}
const metrics = ref<SystemMetrics>({})

const {
  inbounds, entries, nodesLoading, inboundDialog, inboundBusy, editingInboundId,
  inboundForm, entryDialog, entryBusy, editingEntryId, entryForm, loadNodes,
  openInboundDialog, editInbound, toggleInbound, saveInbound, openEntryDialog,
  editEntry, saveEntry, toggleEntry, deleteEntry, deleteInbound,
} = useNodes(request)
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
        <el-menu-item index="nodes">节点管理</el-menu-item>
        <el-menu-item index="generator">自动入口生成器</el-menu-item>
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

        <EntryGeneratorPage
          v-else-if="activePage === 'generator'"
          :inbounds="inbounds"
          :generator-settings="generatorSettings"
          :generator-candidate="generatorCandidate"
          :generator-plan="generatorPlan"
          :generator-busy="generatorBusy"
          :generator-settings-busy="generatorSettingsBusy"
          @refresh="loadGenerator"
          @save-settings="saveGeneratorSettings"
          @preview="previewGenerator"
          @apply="applyGeneratorPlan"
        />
        <SubscriptionPage
          v-else-if="activePage === 'subscriptions'"
          v-model:subscription-name="subscriptionName"
          v-model:subscription-format="subscriptionFormat"
          v-model:selection-dialog="selectionDialog"
          v-model:selection-mode="selectionMode"
          v-model:selection-draft="selectionDraft"
          :subscriptions="subscriptions"
          :subscriptions-loading="subscriptionsLoading"
          :subscription-busy="subscriptionBusy"
          :selection-target="selectionTarget"
          :selection-busy="selectionBusy"
          :selection-names="selectionNames"
          :entries="entries"
          :issued-token="issuedToken"
          :issued-url="issuedURL"
          @refresh="loadSubscriptions"
          @create="createSubscription"
          @clear-issued="clearIssuedCredentials"
          @copy="copyText"
          @selection-name="({ id, name }) => selectionNames[id] = name"
          @move="moveSelectedEntry"
          @save-selection="saveSubscriptionSelection"
          @open-selection="openSubscriptionSelection"
          @rotate="rotateSubscription"
          @revoke="revokeSubscription"
        />
        <NodeManagementPage
          v-else-if="activePage === 'nodes'"
          v-model:inbound-dialog="inboundDialog"
          v-model:editing-inbound-id="editingInboundId"
          v-model:inbound-form="inboundForm"
          v-model:entry-dialog="entryDialog"
          v-model:editing-entry-id="editingEntryId"
          v-model:entry-form="entryForm"
          :inbounds="inbounds"
          :entries="entries"
          :nodes-loading="nodesLoading"
          :inbound-busy="inboundBusy"
          :entry-busy="entryBusy"
          :managed-busy="managedBusy"
          :managed-preview="managedPreview"
          @refresh="loadNodes"
          @preview-config="previewManagedConfig"
          @apply-config="applyManagedConfig"
          @open-inbound="openInboundDialog"
          @edit-inbound="editInbound"
          @toggle-inbound="toggleInbound"
          @delete-inbound="deleteInbound"
          @open-entry="openEntryDialog"
          @edit-entry="editEntry"
          @toggle-entry="toggleEntry"
          @delete-entry="deleteEntry"
          @save-inbound="saveInbound"
          @save-entry="saveEntry"
        />
      </el-main>
    </el-container>
  </el-container>


</template>
