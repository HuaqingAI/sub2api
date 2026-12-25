import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/admin/ops'
import OpsQuotaForecastCard from '../OpsQuotaForecastCard.vue'
import OpsQuotaForecastDetails from '../OpsQuotaForecastDetails.vue'
import OpsQuotaForecastSettings from '../OpsQuotaForecastSettings.vue'

const { getQuotaForecast, getQuotaForecastSettings, updateQuotaForecastSettings } = vi.hoisted(() => ({
  getQuotaForecast: vi.fn(),
  getQuotaForecastSettings: vi.fn(),
  updateQuotaForecastSettings: vi.fn()
}))
vi.mock('@/api/admin/ops', () => ({ opsAPI: { getQuotaForecast, getQuotaForecastSettings, updateQuotaForecastSettings } }))
vi.mock('@/api/admin/groups', () => ({ groupsAPI: { getAll: vi.fn().mockResolvedValue([]) } }))
vi.mock('vue-chartjs', () => ({ Line: { name: 'ForecastChart', props: ['data'], template: '<div />' } }))
vi.mock('@/utils/format', () => ({ getBrowserTimeZone: () => 'UTC', formatDateTimeToMinute: (s: string) => s }))
enableAutoUnmount(afterEach)

const policy = {
  mode: 'observe', group_id: 7, plan_key: 'pro', lead_hours: 6, safety_percent: 20,
  new_account_limit_pp: 100
}
const summary = {
  state: 'ready', mode: 'observe', as_of: '2026-12-25T08:00:00Z', valid_until: '2026-12-25T08:45:00Z',
  scope: { plan_key: 'pro', group_id: 7, account_count: 2, shared_count: 1 },
  supply: { available_pp: 10, pending_pp: 0, available_count: 2, resets_24h: 2 },
  quality: { unknown_count: 0, coverage_24h: 0.95, short_unknown_count: 0, stale_count: 0 },
  decision: { action: 'buy', recommended_accounts: 1, order_by: '2026-12-25T10:20:00Z', reason_codes: ['GAP_BEFORE_RESET'] },
  demand_pp_per_hour: { h6: 1, h24: 1, h72: 1, h168: 1 },
  base: { first_gap_at: '2026-12-25T18:00:00Z', unserved_pp: 2 },
  buffered: { first_gap_at: '2026-12-25T16:20:00Z', unserved_pp: 4.4 }
}

function renderCard() {
  return mount(OpsQuotaForecastCard, {
    props: { groupId: 9, refreshToken: 0, manualRefreshToken: 0 },
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { admin: zh } }, missingWarn: false, fallbackWarn: false })],
      stubs: {
        BaseDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        Select: true, Icon: true, RouterLink: true
      }
    }
  })
}

describe('OpenAI quota forecast', () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'] })
    vi.setSystemTime(new Date(summary.as_of))
    getQuotaForecast.mockReset().mockResolvedValue(summary)
    getQuotaForecastSettings.mockResolvedValue({ ...policy, scope_id: 'scope', policy_id: 'policy', updated_at: summary.as_of })
    updateQuotaForecastSettings.mockResolvedValue(policy)
  })
  afterEach(() => vi.useRealTimers())

  it('fetches summary only, marks a different dashboard group and hides an expired recommendation', async () => {
    const wrapper = renderCard()
    await flushPromises()
    expect(getQuotaForecast).toHaveBeenCalledWith(false, expect.anything())
    expect(wrapper.text()).toContain('分组 #9')
    expect(wrapper.text()).toContain('分组 #7')
    expect(wrapper.text()).toContain('不发送通知')
    expect(wrapper.get('[data-test="count"]').text()).toContain('1')
    expect(wrapper.text()).toContain('4.40 pp')
    vi.advanceTimersByTime(45 * 60_000)
    await flushPromises()
    expect(wrapper.find('[data-test="count"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('预测已失效')
    expect(getQuotaForecast).toHaveBeenCalledTimes(1)
  })

  it('ignores a detail response after collapse and throttles only automatic refreshes', async () => {
    const wrapper = renderCard()
    await flushPromises()
    let resolve!: (r: unknown) => void
    getQuotaForecast.mockReturnValueOnce(new Promise(done => { resolve = done }))
    await wrapper.get('[data-test="expand"]').trigger('click')
    expect(getQuotaForecast.mock.calls[1][0]).toBe(true)
    await wrapper.get('[data-test="expand"]').trigger('click')
    expect(getQuotaForecast.mock.calls[1][1].signal.aborted).toBe(true)
    resolve({ ...summary, state: 'off' })
    await flushPromises()
    expect(wrapper.find('[data-test="count"]').exists()).toBe(true)
    await wrapper.setProps({ refreshToken: 1 })
    expect(getQuotaForecast).toHaveBeenCalledTimes(2)
    await wrapper.setProps({ manualRefreshToken: 1 })
    expect(getQuotaForecast).toHaveBeenCalledTimes(3)
    vi.advanceTimersByTime(60_000)
    await wrapper.setProps({ refreshToken: 2 })
    expect(getQuotaForecast).toHaveBeenCalledTimes(4)
  })

  it('distinguishes an unknown purchase count from zero and preserves an urgent delivery gap', async () => {
    getQuotaForecast.mockResolvedValueOnce({ ...summary, state: 'insufficient', decision: { action: 'review', recommended_accounts: null } })
    const wrapper = renderCard()
    await flushPromises()
    expect(wrapper.find('[data-test="count"]').exists()).toBe(false)
    getQuotaForecast.mockResolvedValueOnce({ ...summary, decision: { action: 'urgent', recommended_accounts: 0, pre_arrival_gap_pp: 4.4 } })
    await wrapper.setProps({ manualRefreshToken: 1 })
    await flushPromises()
    expect(wrapper.get('[data-test="count"]').text()).toContain('0')
    expect(wrapper.text()).toContain('到货前缺口 4.40 pp')
  })

  it('renders the 48h and 7d chart and sorts unknown weekly data ahead of healthy accounts', async () => {
    const account = { shared: false, status: 'active', five_hour: {}, seven_day: {}, remaining_pp: 5 }
    getQuotaForecast.mockResolvedValueOnce(summary).mockResolvedValueOnce({
      ...summary, timeline: Array.from({ length: 168 }, () => ({ start_at: summary.as_of, end_at: summary.valid_until })),
      accounts: [{ ...account, account_id: 7 }, { ...account, account_id: 11, remaining_pp: null, seven_day: { issue: 'missing' } }]
    })
    const wrapper = renderCard()
    await flushPromises()
    await wrapper.get('[data-test="expand"]').trigger('click')
    await flushPromises()
    const detail = wrapper.getComponent(OpsQuotaForecastDetails)
    expect(detail.get('tbody tr').text()).toContain('未采集')
    expect(detail.getComponent({ name: 'ForecastChart' }).props('data').labels).toHaveLength(49)
    await detail.get('button[aria-pressed="false"]').trigger('click')
    expect(detail.getComponent({ name: 'ForecastChart' }).props('data').labels).toHaveLength(169)
  })

  it('keeps settings accessible when off and saves only writable fields after validating input', async () => {
    getQuotaForecast.mockResolvedValueOnce({ ...summary, state: 'off', mode: 'off' })
    const wrapper = renderCard()
    await flushPromises()
    await wrapper.get('[data-test="configure"]').trigger('click')
    await flushPromises()
    const form = wrapper.getComponent(OpsQuotaForecastSettings)
    const input = form.get('input[max="168"]')
    await input.setValue('169')
    expect(form.get('.btn-primary').attributes('disabled')).toBeDefined()
    await input.setValue('12')
    await form.get('.btn-primary').trigger('click')
    await flushPromises()
    expect(updateQuotaForecastSettings).toHaveBeenCalledWith({ ...policy, lead_hours: 12 })
    expect(getQuotaForecast).toHaveBeenCalledTimes(2)
  })

  it('isolates report errors and supports retry', async () => {
    getQuotaForecast.mockRejectedValueOnce(new Error('offline'))
    const wrapper = renderCard()
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('无法读取')
    await wrapper.setProps({ manualRefreshToken: 1 })
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })
})
