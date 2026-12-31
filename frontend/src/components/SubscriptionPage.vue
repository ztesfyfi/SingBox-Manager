<script setup lang="ts">
import type { SubscriptionRecord } from '../composables/useSubscriptions'
import SubscriptionSelectionDialog from './SubscriptionSelectionDialog.vue'

interface Entry {
  id: string
  name: string
  endpoint_host: string
  endpoint_port: number
  enabled: boolean
}

defineProps<{
  subscriptions: SubscriptionRecord[]
  subscriptionsLoading: boolean
  subscriptionBusy: boolean
  selectionTarget: SubscriptionRecord | null
  selectionBusy: boolean
  selectionNames: Record<string, string>
  entries: Entry[]
  issuedToken: string
  issuedUrl: string
}>()

const subscriptionName = defineModel<string>('subscriptionName', { required: true })
const subscriptionFormat = defineModel<'v2ray-base64' | 'clash-yaml'>('subscriptionFormat', { required: true })
const selectionDialog = defineModel<boolean>('selectionDialog', { required: true })
const selectionMode = defineModel<'all' | 'selected'>('selectionMode', { required: true })
const selectionDraft = defineModel<string[]>('selectionDraft', { required: true })

const emit = defineEmits<{
  refresh: []
  create: []
  clearIssued: []
  copy: [value: string]
  selectionName: [value: { id: string; name: string }]
  move: [id: string, delta: number]
  saveSelection: []
  openSelection: [record: SubscriptionRecord]
  rotate: [id: string]
  revoke: [id: string]
}>()
</script>

<template>
  <div>
    <div class="page-heading">
      <div><h1>订阅管理</h1><p>创建 V2Ray Base64 与 Mihomo YAML 远程订阅链接</p></div>
      <el-button @click="emit('refresh')" :loading="subscriptionsLoading">刷新</el-button>
    </div>
    <el-card shadow="never" class="notice">
      <template #header>创建订阅</template>
      <el-form inline @submit.prevent="emit('create')">
        <el-form-item label="订阅名称"><el-input v-model="subscriptionName" maxlength="48" placeholder="例如：手机 / Mihomo" /></el-form-item>
        <el-form-item label="格式">
          <el-select v-model="subscriptionFormat" style="width: 190px">
            <el-option label="V2Ray / V2RayN（Base64）" value="v2ray-base64" />
            <el-option label="Clash / Mihomo（YAML）" value="clash-yaml" />
          </el-select>
        </el-form-item>
        <el-form-item><el-button type="primary" :loading="subscriptionBusy" :disabled="!subscriptionName.trim()" @click="emit('create')">创建订阅</el-button></el-form-item>
      </el-form>
      <el-alert v-if="issuedToken" type="success" :closable="true" show-icon title="新订阅密钥只显示一次，请立即复制保存；关闭此提示后将清除页面中的密钥。" @close="emit('clearIssued')">
        <template #default>
          <div class="issued-link"><div><strong>远程订阅地址</strong><el-input :model-value="issuedUrl" readonly /></div><el-button @click="emit('copy', issuedUrl)">复制链接</el-button></div>
          <div class="issued-link"><div><strong>订阅密钥</strong><el-input :model-value="issuedToken" readonly /></div><el-button @click="emit('copy', issuedToken)">复制密钥</el-button></div>
        </template>
      </el-alert>
    </el-card>
    <SubscriptionSelectionDialog
      v-model="selectionDialog"
      :selection-target="selectionTarget"
      v-model:selection-mode="selectionMode"
      v-model:selection-draft="selectionDraft"
      :selection-names="selectionNames"
      :entries="entries"
      :busy="selectionBusy"
      @update:selection-name="emit('selectionName', $event)"
      @move="(id, delta) => emit('move', id, delta)"
      @save="emit('saveSelection')"
    />
    <el-card shadow="never" class="notice">
      <template #header>已创建的订阅</template>
      <el-table :data="subscriptions" v-loading="subscriptionsLoading" empty-text="尚未创建订阅">
        <el-table-column prop="name" label="名称" min-width="140" />
        <el-table-column label="格式" min-width="170"><template #default="scope">{{ scope.row.format === 'v2ray-base64' ? 'V2Ray Base64' : 'Mihomo YAML' }}</template></el-table-column>
        <el-table-column label="状态" width="90"><template #default="scope"><el-tag :type="scope.row.enabled ? 'success' : 'info'">{{ scope.row.enabled ? '启用' : '已撤销' }}</el-tag></template></el-table-column>
        <el-table-column label="过期时间" min-width="180"><template #default="scope">{{ scope.row.expires_at || '永不过期' }}</template></el-table-column>
        <el-table-column label="操作" min-width="190" fixed="right">
          <template #default="scope">
            <el-button link type="primary" :disabled="!scope.row.enabled" @click="emit('openSelection', scope.row)">节点范围</el-button>
            <el-button link type="primary" :disabled="!scope.row.enabled" @click="emit('rotate', scope.row.id)">轮换链接</el-button>
            <el-button link type="danger" :disabled="!scope.row.enabled" @click="emit('revoke', scope.row.id)">撤销</el-button>
          </template>
        </el-table-column>
      </el-table>
      <p class="action-note">数据库只保存订阅密钥摘要。轮换后旧链接立即失效；撤销后无法恢复。建议在 Caddy 等反向代理访问日志中对 /sub/ 路径脱敏。</p>
    </el-card>
  </div>
</template>
