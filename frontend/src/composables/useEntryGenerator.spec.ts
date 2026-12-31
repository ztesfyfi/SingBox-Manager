import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useEntryGenerator } from './useEntryGenerator'

vi.mock('element-plus', () => ({
  ElMessage: { success: vi.fn(), error: vi.fn() },
  ElMessageBox: { confirm: vi.fn(), alert: vi.fn() },
}))

describe('useEntryGenerator', () => {
  const request = vi.fn()
  const loadNodes = vi.fn().mockResolvedValue(undefined)
  const inbounds = { value: [{ id: 'disabled', enabled: false }, { id: 'inbound-1', enabled: true }] }

  beforeEach(() => {
    vi.clearAllMocks()
    request.mockReset()
    loadNodes.mockReset().mockResolvedValue(undefined)
    vi.mocked(ElMessageBox.confirm).mockResolvedValue(undefined as never)
  })

  it('loads settings and selects the first enabled inbound when none is selected', async () => {
    const settings = { enabled: true, global_limit: 30, reality_limit: 10, cdn_limit: 10, tls_limit: 10 }
    request.mockResolvedValue(settings)
    const api = useEntryGenerator(request, inbounds, loadNodes)

    await api.loadGenerator()

    expect(request).toHaveBeenCalledWith('/api/v1/entry-generator/settings')
    expect(api.generatorSettings.value).toEqual(settings)
    expect(api.generatorCandidate.value.inbound_id).toBe('inbound-1')
  })

  it('sends a normalized candidate to preview and stores the returned plan', async () => {
    const plan = { plan_sha256: 'abc123', plan: { accepted: [], skipped: [], unchanged: [] } }
    request.mockResolvedValue(plan)
    const api = useEntryGenerator(request, inbounds, loadNodes)
    api.generatorCandidate.value = { inbound_id: 'inbound-1', name: ' Main ', endpoint_host: 'edge.example', endpoint_port: 8443, priority: 20 }

    await api.previewGenerator()

    expect(request).toHaveBeenCalledWith('/api/v1/entry-generator/preview', {
      candidates: [{ inbound_id: 'inbound-1', name: ' Main ', endpoint_host: 'edge.example', endpoint_port: 8443, category_tags: [], priority: 20 }],
    })
    expect(api.generatorPlan.value).toEqual(plan)
    expect(api.generatorBusy.value).toBe(false)
    expect(ElMessage.success).toHaveBeenCalled()
  })

  it('requires a plan, applies its digest, clears the plan and reloads nodes', async () => {
    request.mockResolvedValue({ created: 1 })
    const api = useEntryGenerator(request, inbounds, loadNodes)
    api.generatorPlan.value = { plan_sha256: 'plan-digest' }
    api.generatorCandidate.value = { inbound_id: 'inbound-1', name: 'Main', endpoint_host: 'edge.example', endpoint_port: 443, priority: 100 }

    await api.applyGeneratorPlan()

    expect(ElMessageBox.confirm).toHaveBeenCalled()
    expect(request).toHaveBeenCalledWith('/api/v1/entry-generator/apply', {
      candidates: [{ inbound_id: 'inbound-1', name: 'Main', endpoint_host: 'edge.example', endpoint_port: 443, category_tags: [], priority: 100 }],
      expected_plan_sha256: 'plan-digest',
    })
    expect(api.generatorPlan.value).toBeNull()
    expect(loadNodes).toHaveBeenCalledOnce()
    expect(api.generatorBusy.value).toBe(false)
  })
})
