<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { ElMessage } from 'element-plus'

type ViewState = 'loading' | 'setup' | 'login' | 'dashboard'
const view = ref<ViewState>('loading')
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
const networkRates = ref({ rxBytesPerSecond: 0, txBytesPerSecond: 0 })
let previousNetwork: { rx: number; tx: number; at: number } | undefined
const singBoxStatus = ref<{installed:boolean;version?:string;service:string;config?:string;message?:string}>({installed:false,service:'检测中'})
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

function startMetricsPolling() {
  void refreshMetrics()
  if (metricsTimer === undefined) metricsTimer = window.setInterval(refreshMetrics, 10000)
}

async function request(path: string, body?: Record<string, string>) {
  const response = await fetch(path, {
    method: body ? 'POST' : 'GET',
    credentials: 'include',
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  })
  const result = await response.json().catch(() => ({}))
  if (!response.ok) throw new Error(result.error || '请求失败')
  return result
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
      <el-menu default-active="overview" class="menu">
        <el-menu-item index="overview">总览</el-menu-item>
        <el-menu-item index="nodes" disabled>节点管理（开发中）</el-menu-item>
        <el-menu-item index="subscriptions" disabled>订阅管理（开发中）</el-menu-item>
        <el-menu-item index="traffic" disabled>流量统计（开发中）</el-menu-item>
        <el-menu-item index="settings" disabled>系统设置（开发中）</el-menu-item>
      </el-menu>
      <div class="sidebar-foot">个人服务器管理面板</div>
    </el-aside>
    <el-container>
      <el-header class="topbar">
        <span>控制台 / 总览</span>
        <div class="top-actions">
          <el-tag type="info" effect="plain">版本 {{ version }}</el-tag>
          <span class="user-label">{{ currentUser }}</span>
          <el-button text @click="logout">退出</el-button>
        </div>
      </el-header>
      <el-main class="content">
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
              <div class="metric-note">{{ singBoxStatus.version || singBoxStatus.message || singBoxStatus.service }}</div>
            </el-card>
          </el-col>
        </el-row>
        <el-card shadow="never" class="notice">
          <template #header>安全提示</template>
          当前版本已启用管理员登录。部署时请保持后端仅监听 127.0.0.1，并通过 HTTPS 反向代理访问。网络速度根据主机网卡累计计数计算，不代表 sing-box 节点流量。sing-box 检测和配置检查为只读操作，不会启动、停止或修改现有服务。
        </el-card>
        <div class="action-row"><el-button type="primary" plain :loading="checkingConfig" :disabled="!singBoxStatus.installed || !singBoxStatus.config" @click="checkSingBoxConfig">检查 sing-box 配置</el-button><span class="action-note">{{ singBoxStatus.config || '未发现默认配置文件' }}</span></div>
      </el-main>
    </el-container>
  </el-container>
</template>
