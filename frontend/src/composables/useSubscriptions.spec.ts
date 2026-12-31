import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useSubscriptions } from './useSubscriptions'

vi.mock('element-plus', () => ({
  ElMessage: { success: vi.fn(), error: vi.fn() },
  ElMessageBox: { confirm: vi.fn(), alert: vi.fn() },
}))

describe('useSubscriptions', () => {
  const request = vi.fn()
  const entries = { value: [
    { id: 'b', name: 'Beta', enabled: true, sort_order: 20 },
    { id: 'disabled', name: 'Disabled', enabled: false, sort_order: 0 },
    { id: 'a', name: 'Alpha', enabled: true, sort_order: 10 },
  ] }

  beforeEach(() => {
    vi.clearAllMocks()
    request.mockReset()
    vi.mocked(ElMessageBox.confirm).mockResolvedValue(undefined as never)
  })

  it('opens all-mode selection in stable enabled-entry order', () => {
    const api = useSubscriptions(request, entries)
    api.openSubscriptionSelection({ id: 'sub-1', name: 'Phone', format: 'v2ray-base64', enabled: true })

    expect(api.selectionMode.value).toBe('all')
    expect(api.selectionDraft.value).toEqual(['a', 'b'])
    expect(api.selectionDialog.value).toBe(true)
  })

  it('moves selected entries without crossing list boundaries', () => {
    const api = useSubscriptions(request, entries)
    api.selectionDraft.value = ['a', 'b', 'c']

    api.moveSelectedEntry('a', -1)
    expect(api.selectionDraft.value).toEqual(['a', 'b', 'c'])
    api.moveSelectedEntry('b', 1)
    expect(api.selectionDraft.value).toEqual(['a', 'c', 'b'])
    api.moveSelectedEntry('missing', 1)
    expect(api.selectionDraft.value).toEqual(['a', 'c', 'b'])
  })

  it('persists selected IDs, order and non-empty aliases, then updates the local record', async () => {
    const current = { id: 'sub-1', name: 'Phone', format: 'v2ray-base64' as const, enabled: true }
    const updated = { ...current, entries_mode: 'selected' as const, selected_entry_ids: ['b', 'a'] }
    request.mockResolvedValue({ subscription: updated })
    const api = useSubscriptions(request, entries)
    api.subscriptions.value = [current]
    api.selectionTarget.value = current
    api.selectionMode.value = 'selected'
    api.selectionDraft.value = ['b', 'a']
    api.selectionNames.value = { a: ' Alpha alias ', b: '   ' }

    await api.saveSubscriptionSelection()

    expect(request).toHaveBeenCalledWith('/api/v1/subscriptions/sub-1/entries', {
      mode: 'selected',
      entry_ids: ['b', 'a'],
      display_names: { a: 'Alpha alias' },
    }, 'PUT')
    expect(api.subscriptions.value).toEqual([updated])
    expect(api.selectionDialog.value).toBe(false)
    expect(api.selectionBusy.value).toBe(false)
    expect(ElMessage.success).toHaveBeenCalled()
  })
})
