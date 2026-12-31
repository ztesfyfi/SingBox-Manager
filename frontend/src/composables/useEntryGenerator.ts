import { ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'

interface EnabledInbound {
  id: string
  enabled: boolean
}

type Request = (path: string, body?: unknown, method?: string) => Promise<any>

export function useEntryGenerator(
  request: Request,
  inbounds: Readonly<{ value: EnabledInbound[] }>,
  loadNodes: () => Promise<void>,
) {
  const generatorSettings = ref({ enabled: true, global_limit: 30, reality_limit: 10, cdn_limit: 10, tls_limit: 10 })
  const generatorCandidate = ref({ inbound_id: '', name: '', endpoint_host: '', endpoint_port: 443, priority: 100 })
  const generatorPlan = ref<any>(null)
  const generatorBusy = ref(false)
  const generatorSettingsBusy = ref(false)

async function loadGenerator() {
  try {
    const result = await request('/api/v1/entry-generator/settings')
    generatorSettings.value = result
    if (!generatorCandidate.value.inbound_id) generatorCandidate.value.inbound_id = inbounds.value.find(item => item.enabled)?.id || ''
  } catch (error) { ElMessage.error(error instanceof Error ? error.message : '生成器设置加载失败') }
}
async function saveGeneratorSettings() {
  generatorSettingsBusy.value = true
  try {
    const result = await request('/api/v1/entry-generator/settings', generatorSettings.value, 'PUT')
    generatorSettings.value = result.settings
    ElMessage.success('生成器设置已保存')
    generatorPlan.value = null
  } catch (error) { ElMessage.error(error instanceof Error ? error.message : '保存设置失败') }
  finally { generatorSettingsBusy.value = false }
}
async function previewGenerator() {
  generatorBusy.value = true
  try {
    const result = await request('/api/v1/entry-generator/preview', { candidates: [{ inbound_id: generatorCandidate.value.inbound_id, name: generatorCandidate.value.name, endpoint_host: generatorCandidate.value.endpoint_host, endpoint_port: Number(generatorCandidate.value.endpoint_port), category_tags: [], priority: Number(generatorCandidate.value.priority) }] })
    generatorPlan.value = result
    ElMessage.success('已生成预览，请核对创建与跳过项目')
  } catch (error) { generatorPlan.value = null; ElMessage.error(error instanceof Error ? error.message : '预览失败') }
  finally { generatorBusy.value = false }
}
async function applyGeneratorPlan() {
  if (!generatorPlan.value?.plan_sha256) return
  try {
    await ElMessageBox.confirm('将按当前预览结果创建入口。提交前会再次校验预览摘要与分类额度。继续？', '确认批量生成', { type: 'warning' })
    generatorBusy.value = true
    const result = await request('/api/v1/entry-generator/apply', {
      candidates: [{ inbound_id: generatorCandidate.value.inbound_id, name: generatorCandidate.value.name, endpoint_host: generatorCandidate.value.endpoint_host, endpoint_port: Number(generatorCandidate.value.endpoint_port), category_tags: [], priority: Number(generatorCandidate.value.priority) }],
      expected_plan_sha256: generatorPlan.value.plan_sha256,
    })
    generatorPlan.value = null
    ElMessage.success('已创建 ' + result.created + ' 个入口；UUID 在响应中仅显示一次。')
    await loadNodes()
  } catch (error) { if (error !== 'cancel' && error !== 'close') ElMessage.error(error instanceof Error ? error.message : '生成失败') }
  finally { generatorBusy.value = false }
}

  return {
    generatorSettings, generatorCandidate, generatorPlan, generatorBusy,
    generatorSettingsBusy, loadGenerator, saveGeneratorSettings,
    previewGenerator, applyGeneratorPlan,
  }
}
