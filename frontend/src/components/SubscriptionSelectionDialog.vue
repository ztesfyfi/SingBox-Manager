<script setup lang="ts">
import type { SubscriptionRecord } from '../composables/useSubscriptions'

interface SelectableEntry {
  id: string
  name: string
  endpoint_host: string
  endpoint_port: number
  enabled: boolean
}

defineProps<{
  modelValue: boolean
  selectionTarget: SubscriptionRecord | null
  selectionMode: 'all' | 'selected'
  selectionDraft: string[]
  selectionNames: Record<string, string>
  entries: SelectableEntry[]
  busy: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  'update:selection-mode': [value: 'all' | 'selected']
  'update:selection-draft': [value: string[]]
  'update:selection-name': [value: { id: string; name: string }]
  move: [id: string, delta: number]
  save: []
}>()
</script>

<template>
  <el-dialog :model-value="modelValue" title="订阅节点范围与排序" width="620px" destroy-on-close @update:model-value="emit('update:modelValue', $event)">
    <template v-if="selectionTarget">
      <el-radio-group :model-value="selectionMode" @update:model-value="emit('update:selection-mode', $event)">
        <el-radio value="all">动态包含全部启用节点</el-radio>
        <el-radio value="selected">仅包含指定节点</el-radio>
      </el-radio-group>
      <template v-if="selectionMode === 'selected'">
        <el-checkbox-group :model-value="selectionDraft" class="selection-checks" @update:model-value="emit('update:selection-draft', $event)">
          <div v-for="entry in entries.filter(item => item.enabled || selectionDraft.includes(item.id))" :key="entry.id" class="selection-entry">
            <el-checkbox :value="entry.id">{{ entry.name }} · {{ entry.endpoint_host }}:{{ entry.endpoint_port }}{{ entry.enabled ? '' : ' · 已停用（不会输出，重新启用后恢复）' }}</el-checkbox>
          </div>
        </el-checkbox-group>
        <div class="selection-order">
          <strong>订阅输出顺序</strong>
          <p v-if="selectionDraft.length === 0" class="action-note">尚未选择节点；保存后该订阅不会输出任何节点。</p>
          <div v-for="(id, index) in selectionDraft" :key="id" class="selection-entry">
            <div class="selection-alias">
              <span>{{ index + 1 }}. {{ entries.find(item => item.id === id)?.name || id }}</span>
              <el-input :model-value="selectionNames[id] || ''" size="small" maxlength="64" clearable placeholder="订阅显示名称（留空使用原名称）" @update:model-value="emit('update:selection-name', { id, name: $event })" />
            </div>
            <span>
              <el-button link :disabled="index === 0" @click="emit('move', id, -1)">上移</el-button>
              <el-button link :disabled="index === selectionDraft.length - 1" @click="emit('move', id, 1)">下移</el-button>
            </span>
          </div>
        </div>
      </template>
    </template>
    <template #footer>
      <el-button @click="emit('update:modelValue', false)">取消</el-button>
      <el-button type="primary" :loading="busy" @click="emit('save')">保存</el-button>
    </template>
  </el-dialog>
</template>
