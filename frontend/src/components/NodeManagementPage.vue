<script setup lang="ts">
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
  name: string
  inbound_id: string
  endpoint_host: string
  endpoint_port: number
  security: string
  enabled: boolean
  fingerprint: string
  sort_order: number
  category_tags?: string[]
}
defineProps<{
  inbounds: InboundRecord[]
  entries: EntryRecord[]
  nodesLoading: boolean
  inboundBusy: boolean
  entryBusy: boolean
  managedBusy: boolean
  managedPreview: any
}>()
const inboundDialog = defineModel<boolean>('inboundDialog', { required: true })
const editingInboundId = defineModel<string>('editingInboundId', { required: true })
const inboundForm = defineModel<Record<string, any>>('inboundForm', { required: true })
const entryDialog = defineModel<boolean>('entryDialog', { required: true })
const editingEntryId = defineModel<string>('editingEntryId', { required: true })
const entryForm = defineModel<Record<string, any>>('entryForm', { required: true })
const emit = defineEmits<{
  refresh: []
  previewConfig: []
  applyConfig: []
  openInbound: []
  editInbound: [value: InboundRecord]
  toggleInbound: [value: InboundRecord]
  deleteInbound: [id: string]
  openEntry: []
  editEntry: [value: EntryRecord]
  toggleEntry: [value: EntryRecord]
  deleteEntry: [id: string]
  saveInbound: []
  saveEntry: []
}>()
</script>

<template>
  <div>
          <div class="page-heading"><div><h1>节点管理</h1><p>查看真实服务端入站与客户端连接入口</p></div><div class="action-row"><el-button @click="emit('refresh')" :loading="nodesLoading">刷新</el-button><el-button type="primary" @click="emit('previewConfig')" :loading="managedBusy">预览运行配置</el-button></div></div>
          <el-card v-if="managedPreview" shadow="never" class="notice">
            <template #header>sing-box 配置预览</template>
            <el-alert :type="managedPreview.valid ? 'success' : 'error'" :closable="false" :title="managedPreview.valid ? '候选配置通过 sing-box 校验' : '配置校验未通过'" />
            <p>入站：{{ managedPreview.inbound_count }} · 客户端：{{ managedPreview.client_count }} · 配置大小：{{ managedPreview.config_bytes }} bytes</p>
            <p class="action-note">候选 SHA-256：{{ managedPreview.config_sha256 }}</p>
            <p class="action-note">当前配置 SHA-256：{{ managedPreview.active_config_sha256 || '未检测到可替换的初始配置文件' }}</p>
            <el-button type="primary" :disabled="!managedPreview.apply_ready || !managedPreview.valid" :loading="managedBusy" @click="emit('applyConfig')">确认应用并重启专用核心</el-button>
            <p class="action-note">应用前再次比对预览摘要；事务执行校验、备份、原子替换、健康检查，失败自动回滚。</p>
          </el-card>
          <el-card shadow="never" class="notice">
            <template #header><div class="card-heading"><span>服务端入站（{{ inbounds.length }}）</span><el-button type="primary" size="small" @click="emit('openInbound')">新增入站</el-button></div></template>
            <el-table :data="inbounds" v-loading="nodesLoading" empty-text="尚未创建入站">
              <el-table-column prop="name" label="名称" min-width="130" />
              <el-table-column prop="protocol" label="协议" width="90" />
              <el-table-column prop="security" label="安全层" width="110" />
              <el-table-column label="操作" min-width="190" fixed="right"><template #default="scope"><el-button link type="primary" @click="emit('editInbound', scope.row)">编辑</el-button><el-button link :type="scope.row.enabled ? 'warning' : 'success'" @click="emit('toggleInbound', scope.row)">{{ scope.row.enabled ? '停用' : '启用' }}</el-button><el-button link type="danger" @click="emit('deleteInbound', scope.row.id)">删除</el-button></template></el-table-column>
              <el-table-column label="监听地址" min-width="180"><template #default="scope">{{ scope.row.listen_address }}:{{ scope.row.listen_port }}</template></el-table-column>
              <el-table-column label="状态" width="90"><template #default="scope"><el-tag :type="scope.row.enabled ? 'success' : 'info'">{{ scope.row.enabled ? '启用' : '停用' }}</el-tag></template></el-table-column>
            </el-table>
          </el-card>
          <el-card shadow="never" class="notice">
            <template #header><div class="card-heading"><span>客户端入口（{{ entries.length }}）</span><el-button type="primary" size="small" :disabled="!inbounds.some(item => item.enabled)" @click="emit('openEntry')">新增入口</el-button></div></template>
            <el-table :data="entries" v-loading="nodesLoading" empty-text="尚未创建客户端入口">
              <el-table-column prop="name" label="名称" min-width="130" />
              <el-table-column prop="endpoint_host" label="连接域名/IP" min-width="180" />
              <el-table-column prop="endpoint_port" label="端口" width="90" />
              <el-table-column prop="security" label="安全层" width="100" />
              <el-table-column prop="inbound_id" label="关联入站" min-width="130" />
              <el-table-column label="操作" min-width="190" fixed="right"><template #default="scope"><el-button link type="primary" @click="emit('editEntry', scope.row)">编辑</el-button><el-button link :type="scope.row.enabled ? 'warning' : 'success'" @click="emit('toggleEntry', scope.row)">{{ scope.row.enabled ? '停用' : '启用' }}</el-button><el-button link type="danger" @click="emit('deleteEntry', scope.row.id)">删除</el-button></template></el-table-column>
              <el-table-column label="状态" width="90"><template #default="scope"><el-tag :type="scope.row.enabled ? 'success' : 'info'">{{ scope.row.enabled ? '启用' : '停用' }}</el-tag></template></el-table-column>
            </el-table>
            <p class="action-note">支持创建和删除 VLESS TCP REALITY/TLS 入站与客户端入口。配置变更后需预览并显式应用，才会影响运行中的 sing-box。</p>
          </el-card>
  </div>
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
    <template #footer><el-button @click="inboundDialog=false">取消</el-button><el-button type="primary" :loading="inboundBusy" :disabled="!inboundForm.name.trim()" @click="emit('saveInbound')">{{ editingInboundId ? '保存修改' : '保存入站' }}</el-button></template>
  </el-dialog>
  <el-dialog v-model="entryDialog" :title="editingEntryId ? '编辑客户端入口' : '新增客户端入口'" width="min(560px, 94vw)" destroy-on-close>
    <el-form label-position="top">
      <el-form-item label="关联服务端入站"><el-select v-model="entryForm.inbound_id" :disabled="Boolean(editingEntryId)" style="width:100%"><el-option v-for="item in inbounds.filter(value => value.enabled)" :key="item.id" :label="item.name + ' · ' + item.security" :value="item.id" /></el-select></el-form-item>
      <el-form-item label="入口名称"><el-input v-model="entryForm.name" placeholder="例如：主域名入口" /></el-form-item>
      <el-form-item label="客户端连接域名/IP"><el-input v-model="entryForm.endpoint_host" placeholder="例如：proxy.example.com" /></el-form-item>
      <el-form-item label="客户端连接端口"><el-input-number v-model="entryForm.endpoint_port" :min="1" :max="65535" /></el-form-item>
      <el-alert type="info" :closable="false" :title="editingEntryId ? '编辑时不允许更换关联入站；更换协议或安全层需新建入口。' : '保存后自动生成 VLESS UUID。UUID 只显示一次，请立即保存。'" />
    </el-form>
    <template #footer><el-button @click="entryDialog=false">取消</el-button><el-button type="primary" :loading="entryBusy" :disabled="!entryForm.inbound_id || !entryForm.name.trim() || !entryForm.endpoint_host.trim()" @click="emit('saveEntry')">{{ editingEntryId ? '保存修改' : '创建入口并生成 UUID' }}</el-button></template>
  </el-dialog>
</template>
