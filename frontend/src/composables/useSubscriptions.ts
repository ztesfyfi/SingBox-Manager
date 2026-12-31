import { ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'

export interface SubscriptionRecord {
  id: string
  name: string
  format: 'v2ray-base64' | 'clash-yaml'
  enabled: boolean
  expires_at?: string
  entries_mode?: 'all' | 'selected'
  selected_entry_ids?: string[]
  selected_entry_names?: Record<string, string>
}

interface SelectableEntry {
  id: string
  name: string
  enabled: boolean
  sort_order: number
}

type Request = (path: string, body?: unknown, method?: string) => Promise<any>

export function useSubscriptions(request: Request, entries: Readonly<{ value: SelectableEntry[] }>) {
  const subscriptions = ref<SubscriptionRecord[]>([])
  const subscriptionsLoading = ref(false)
  const subscriptionName = ref('')
  const subscriptionFormat = ref<'v2ray-base64' | 'clash-yaml'>('v2ray-base64')
  const subscriptionBusy = ref(false)
  const selectionDialog = ref(false)
  const selectionBusy = ref(false)
  const selectionTarget = ref<SubscriptionRecord | null>(null)
  const selectionMode = ref<'all' | 'selected'>('all')
  const selectionDraft = ref<string[]>([])
  const selectionNames = ref<Record<string, string>>({})
  const issuedToken = ref('')
  const issuedURL = ref('')

async function loadSubscriptions() {
  subscriptionsLoading.value = true
  try {
    const result = await request('/api/v1/subscriptions')
    subscriptions.value = result.items || []
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '订阅列表加载失败')
  } finally {
    subscriptionsLoading.value = false
  }
}


function clearIssuedCredentials() { issuedToken.value = ''; issuedURL.value = '' }

async function createSubscription() {
  if (!subscriptionName.value.trim() || subscriptionBusy.value) return
  subscriptionBusy.value = true
  try {
    const result = await request('/api/v1/subscriptions', { name: subscriptionName.value.trim(), format: subscriptionFormat.value })
    clearIssuedCredentials()
    issuedToken.value = result.token
    issuedURL.value = window.location.origin + result.url_path
    subscriptionName.value = ''
    await loadSubscriptions()
    ElMessage.success('订阅创建成功。密钥只显示这一次，请立即保存。')
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '创建订阅失败')
  } finally {
    subscriptionBusy.value = false
  }
}

function openSubscriptionSelection(record: SubscriptionRecord) {
  selectionTarget.value = record
  selectionMode.value = record.entries_mode || 'all'
  selectionDraft.value = record.entries_mode === 'selected'
    ? [...(record.selected_entry_ids || [])]
    : entries.value.filter(entry => entry.enabled).sort((a, b) => a.sort_order - b.sort_order || a.id.localeCompare(b.id)).map(entry => entry.id)
  selectionNames.value = { ...(record.selected_entry_names || {}) }
  selectionDialog.value = true
}

function moveSelectedEntry(id: string, delta: number) {
  const index = selectionDraft.value.indexOf(id)
  const next = index + delta
  if (index < 0 || next < 0 || next >= selectionDraft.value.length) return
  const updated = [...selectionDraft.value]
  const [item] = updated.splice(index, 1)
  updated.splice(next, 0, item)
  selectionDraft.value = updated
}

async function saveSubscriptionSelection() {
  if (!selectionTarget.value || selectionBusy.value) return
  selectionBusy.value = true
  try {
    const result = await request('/api/v1/subscriptions/' + selectionTarget.value.id + '/entries', {
      mode: selectionMode.value,
      entry_ids: selectionMode.value === 'selected' ? selectionDraft.value : [],
      display_names: selectionMode.value === 'selected' ? Object.fromEntries(selectionDraft.value.map(id => [id, (selectionNames.value[id] || '').trim()] as const).filter(([, name]) => Boolean(name))) : {},
    }, 'PUT')
    const updated = result.subscription as SubscriptionRecord
    subscriptions.value = subscriptions.value.map(item => item.id === updated.id ? updated : item)
    selectionDialog.value = false
    ElMessage.success('订阅节点范围、顺序和显示名称已保存')
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '保存订阅节点选择失败')
  } finally {
    selectionBusy.value = false
  }
}

async function rotateSubscription(id: string) {
  try {
    const result = await request('/api/v1/subscriptions/' + id + '/rotate', {})
    clearIssuedCredentials()
    issuedToken.value = result.token
    issuedURL.value = window.location.origin + result.url_path
    ElMessage.success('订阅密钥已轮换，旧链接立即失效。')
    await loadSubscriptions()
  } catch (error) {
    ElMessage.error(error instanceof Error ? error.message : '轮换失败')
  }
}

async function revokeSubscription(id: string) {
  try {
    await ElMessageBox.confirm('撤销后该订阅链接将立即失效，确定继续吗？', '撤销订阅', { type: 'warning' })
    await request('/api/v1/subscriptions/' + id + '/revoke', {})
    ElMessage.success('订阅已撤销')
    await loadSubscriptions()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') ElMessage.error(error instanceof Error ? error.message : '撤销失败')
  }
}


  return {
    subscriptions, subscriptionsLoading, subscriptionName, subscriptionFormat,
    subscriptionBusy, selectionDialog, selectionBusy, selectionTarget,
    selectionMode, selectionDraft, selectionNames, issuedToken, issuedURL,
    loadSubscriptions, clearIssuedCredentials, createSubscription,
    openSubscriptionSelection, moveSelectedEntry, saveSubscriptionSelection,
    rotateSubscription, revokeSubscription,
  }
}
