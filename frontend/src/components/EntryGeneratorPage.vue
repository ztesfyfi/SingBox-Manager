<script setup lang="ts">
interface InboundOption {
  id: string
  name: string
  security: string
  enabled: boolean
}
defineProps<{
  inbounds: InboundOption[]
  generatorSettings: Record<string, any>
  generatorCandidate: Record<string, any>
  generatorPlan: any
  generatorBusy: boolean
  generatorSettingsBusy: boolean
}>()
const emit = defineEmits<{
  refresh: []
  saveSettings: []
  preview: []
  apply: []
}>()
</script>

<template>
  <div>
          <div class="page-heading"><div><h1>自动入口生成器</h1><p>按模板和分类额度生成真实关联的 VLESS 客户端入口</p></div><el-button @click="emit('refresh')">刷新设置</el-button></div>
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
              <el-button :loading="generatorSettingsBusy" @click="emit('saveSettings')">保存额度设置</el-button>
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
              <div class="action-row"><el-button type="primary" :loading="generatorBusy" :disabled="!generatorCandidate.inbound_id || !generatorCandidate.endpoint_host.trim()" @click="emit('preview')">预览生成计划</el-button></div>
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
            <el-button type="primary" :disabled="generatorPlan.plan.accepted.length === 0" :loading="generatorBusy" @click="emit('apply')">确认并创建入口</el-button>
          </el-card>
  </div>
</template>
