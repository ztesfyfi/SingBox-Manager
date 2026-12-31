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
