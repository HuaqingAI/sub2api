import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, shallowMount } from '@vue/test-utils'

vi.mock('vue-i18n', async (importOriginal) => ({
  ...await importOriginal<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key }),
}))
enableAutoUnmount(afterEach)


import OpsAlertRulesCard from '../OpsAlertRulesCard.vue'
import { ref } from 'vue'
const { createAlertRule, updateAlertRule, getQuotaForecastSettings, listAlertRules } = vi.hoisted(() => ({
  createAlertRule: vi.fn(),
  updateAlertRule: vi.fn(),
  getQuotaForecastSettings: vi.fn(),
  listAlertRules: vi.fn().mockResolvedValue([])
}))
vi.mock('@vueuse/core', () => ({ useMediaQuery: () => ref(true) }))
vi.mock('@/api', () => ({ adminAPI: { groups: { getAll: vi.fn().mockResolvedValue([]) } } }))
vi.mock('@/api/admin/ops', () => ({ opsAPI: { listAlertRules, createAlertRule, updateAlertRule, getQuotaForecastSettings } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))

async function openRule(edit = false) {
  const wrapper = shallowMount(OpsAlertRulesCard, {
    global: { stubs: { BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' } } },
  })
  await flushPromises()
  await wrapper.findAll('button').find(b => b.text().includes(edit ? 'common.edit' : 'admin.ops.alertRules.create'))!.trigger('click')
  await wrapper.find('input[type="text"]').setValue('Error rate')
  return wrapper
}
describe('alert rule integer durations', () => {
  beforeEach(() => { vi.clearAllMocks() })
  it.each(['1.5', '0.5'])('rejects fractional duration %s before submitting', async value => {
    const wrapper = await openRule()
    const input = wrapper.find(value === '1.5' ? 'input[min="1"][max="1440"]' : 'input[min="0"][max="1440"]')
    await input.setValue(value)
    const save = wrapper.findAll('button').find(b => b.text() === 'common.save')!
    expect(wrapper.text()).toContain(value === '1.5' ? 'admin.ops.alertRules.validation.sustainedRange' : 'admin.ops.alertRules.validation.cooldownRange')
    await save.trigger('click')
    expect(createAlertRule).not.toHaveBeenCalled()
  })
  it('allows whole-minute boundaries and a fractional metric threshold', async () => {
    const wrapper = await openRule()
    await wrapper.get('input[min="1"][max="1440"]').setValue('1440')
    await wrapper.get('input[min="0"][max="1440"]').setValue('0')
    await wrapper.get('input[type="number"]:not([min])').setValue('1.25')
    const save = wrapper.findAll('button').find(b => b.text() === 'common.save')!
    expect(save.attributes('disabled')).toBeUndefined()
    await save.trigger('click')
    await flushPromises()
    expect(createAlertRule).toHaveBeenCalledWith(expect.objectContaining({ sustained_minutes: 1440, cooldown_minutes: 0, threshold: 1.25 }))
  })
})

describe('quota forecast rules', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    getQuotaForecastSettings.mockResolvedValue({ mode: 'observe', plan_key: 'pro', group_id: 7, scope_id: 'new' })
  })

  it.each([
    ['openai_quota_buy_count', '>', 0, 'P2', 360],
    ['openai_quota_urgent', '==', 1, 'P1', 60],
    ['openai_quota_data_issue', '==', 1, 'P2', 360]
  ])('binds %s to the selected scope with a one-minute evaluation', async (metric, operator, threshold, severity, cooldown) => {
    const wrapper = await openRule()
    wrapper.findAllComponents({ name: 'Select' })[0].vm.$emit('update:modelValue', metric)
    await flushPromises()
    await wrapper.findAll('button').find(b => b.text() === 'common.save')!.trigger('click')
    expect(createAlertRule).toHaveBeenCalledWith(expect.objectContaining({
      metric_type: metric, operator, threshold, severity, cooldown_minutes: cooldown,
      window_minutes: 1, sustained_minutes: 1, filters: { platform: 'openai', group_id: 7, scope_id: 'new' }
    }))
  })

  it('requires explicit rebinding and omits group_id for an all-groups scope', async () => {
    getQuotaForecastSettings.mockResolvedValue({ plan_key: 'pro', group_id: null, scope_id: 'new' })
    listAlertRules.mockResolvedValueOnce([{
      id: 9, name: 'Old', metric_type: 'openai_quota_urgent', enabled: true, operator: '==', threshold: 1,
      window_minutes: 1, sustained_minutes: 1, cooldown_minutes: 60, filters: { platform: 'openai', scope_id: 'old', group_id: 7 }
    }])
    const wrapper = await openRule(true)
    await flushPromises()
    const save = wrapper.findAll('button').find(b => b.text() === 'common.save')!
    await save.trigger('click')
    expect(updateAlertRule).not.toHaveBeenCalled()
    await wrapper.findAll('button').find(b => b.text() === 'admin.ops.forecast.rebind')!.trigger('click')
    await save.trigger('click')
    expect(updateAlertRule).toHaveBeenCalledWith(9, expect.objectContaining({ filters: { platform: 'openai', scope_id: 'new' } }))
  })
})
