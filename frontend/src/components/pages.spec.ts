import { defineComponent } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import NodeManagementPage from './NodeManagementPage.vue'
import EntryGeneratorPage from './EntryGeneratorPage.vue'

const buttonStub = defineComponent({
  emits: ['click'],
  template: '<button type="button" @click="$emit(\'click\')"><slot /></button>',
})

const global = { stubs: { 'el-button': buttonStub } }

describe('management page components', () => {
  it('emits the request to create an inbound from the node page', async () => {
    const wrapper = mount(NodeManagementPage, {
      props: {
        inbounds: [], entries: [], nodesLoading: false, inboundBusy: false,
        entryBusy: false, managedBusy: false, managedPreview: null,
        inboundDialog: false, editingInboundId: '', inboundForm: {},
        entryDialog: false, editingEntryId: '', entryForm: {},
      },
      global,
    })

    const addButton = wrapper.findAll('button').find(button => button.text().includes('新增入站'))
    expect(addButton).toBeDefined()
    await addButton!.trigger('click')
    expect(wrapper.emitted('openInbound')).toHaveLength(1)
  })

  it('emits preview and apply actions from the generator page', async () => {
    const wrapper = mount(EntryGeneratorPage, {
      props: {
        inbounds: [{ id: 'in-1', name: 'Reality', security: 'reality', enabled: true }],
        generatorSettings: { enabled: true, global_limit: 30, reality_limit: 10, cdn_limit: 10, tls_limit: 10 },
        generatorCandidate: { inbound_id: 'in-1', name: 'Main', endpoint_host: 'edge.example', endpoint_port: 443, priority: 100 },
        generatorPlan: { plan_sha256: 'digest', plan: { accepted: [{ entry: { name: 'Main' } }], skipped: [], unchanged: [], global_remaining: 29 } },
        generatorBusy: false,
        generatorSettingsBusy: false,
      },
      global,
    })

    const previewButton = wrapper.findAll('button').find(button => button.text().includes('预览生成计划'))
    const applyButton = wrapper.findAll('button').find(button => button.text().includes('确认并创建入口'))
    expect(previewButton).toBeDefined()
    expect(applyButton).toBeDefined()
    await previewButton!.trigger('click')
    await applyButton!.trigger('click')
    expect(wrapper.emitted('preview')).toHaveLength(1)
    expect(wrapper.emitted('apply')).toHaveLength(1)
  })
})
