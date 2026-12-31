import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useNodes } from './useNodes'

vi.mock('element-plus', () => ({
  ElMessage: { success: vi.fn(), error: vi.fn() },
  ElMessageBox: { confirm: vi.fn(), alert: vi.fn() },
}))

describe('useNodes', () => {
  const request = vi.fn()

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  beforeEach(() => {
    vi.clearAllMocks()
    request.mockReset()
    vi.mocked(ElMessageBox.confirm).mockResolvedValue(undefined as never)
  })

  it('loads inbound and client-entry collections together and clears loading state', async () => {
    const inbounds = [{ id: 'in-1', enabled: true }]
    const entries = [{ id: 'entry-1', inbound_id: 'in-1' }]
    request.mockImplementation(async (path: string) => path.endsWith('/inbounds') ? { items: inbounds } : { items: entries })
    const api = useNodes(request)

    await api.loadNodes()

    expect(request).toHaveBeenCalledTimes(2)
    expect(api.inbounds.value).toEqual(inbounds)
    expect(api.entries.value).toEqual(entries)
    expect(api.nodesLoading.value).toBe(false)
  })

  it('chooses the first enabled inbound when opening a new client entry', () => {
    const api = useNodes(request)
    api.inbounds.value = [
      { id: 'disabled', enabled: false } as never,
      { id: 'enabled-1', enabled: true } as never,
      { id: 'enabled-2', enabled: true } as never,
    ]

    api.openEntryDialog()

    expect(api.entryDialog.value).toBe(true)
    expect(api.editingEntryId.value).toBe('')
    expect(api.entryForm.value.inbound_id).toBe('enabled-1')
  })

  it('rejects an invalid inbound locally without making an API request', async () => {
    const api = useNodes(request)
    api.inboundForm.value.name = '   '

    await api.saveInbound()

    expect(request).not.toHaveBeenCalled()
    expect(api.inboundBusy.value).toBe(false)
    expect(ElMessage.error).toHaveBeenCalledWith('请填写有效的入站名称、监听地址和端口')
  })

  it('removes a newly created inbound if REALITY credentials cannot be stored', async () => {
    vi.stubGlobal('crypto', { randomUUID: () => 'generated-inbound-id' })
    request.mockImplementation(async (path: string, _body?: unknown, method?: string) => {
      if (path === '/api/v1/inbounds' && !method) return { saved: true }
      if (path.endsWith('/reality/credentials')) throw new Error('credential write failed')
      if (path === '/api/v1/inbounds/generated-inbound-id' && method === 'DELETE') return { deleted: true }
      throw new Error('unexpected request: ' + path + ' ' + method)
    })
    const api = useNodes(request)
    api.inboundForm.value.name = 'Reality'
    api.inboundForm.value.handshake_server = 'www.example.com'

    await api.saveInbound()

    expect(request).toHaveBeenNthCalledWith(1, '/api/v1/inbounds', expect.objectContaining({
      id: 'generated-inbound-id',
      name: 'Reality',
      security: 'reality',
    }))
    expect(request).toHaveBeenNthCalledWith(2, '/api/v1/inbounds/generated-inbound-id/reality/credentials', {
      handshake_server: 'www.example.com',
      handshake_port: 443,
    })
    expect(request).toHaveBeenNthCalledWith(3, '/api/v1/inbounds/generated-inbound-id', undefined, 'DELETE')
    expect(ElMessage.error).toHaveBeenCalledWith('credential write failed；已自动清理未完成的入站')
    expect(api.inboundBusy.value).toBe(false)
  })
})
