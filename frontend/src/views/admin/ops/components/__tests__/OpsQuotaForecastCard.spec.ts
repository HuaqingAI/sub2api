import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import zh from '@/i18n/locales/zh/admin/ops'
import OpsQuotaForecastCard from '../OpsQuotaForecastCard.vue'
import OpsQuotaForecastDetails from '../OpsQuotaForecastDetails.vue'
import OpsQuotaForecastDiagnostics from '../OpsQuotaForecastDiagnostics.vue'
import OpsQuotaForecastSettings from '../OpsQuotaForecastSettings.vue'

const { getQuotaForecast, getQuotaForecastSettings, updateQuotaForecastSettings, getQuotaForecastDiagnostics, copyToClipboard } = vi.hoisted(() => ({
  getQuotaForecast: vi.fn(),
  getQuotaForecastSettings: vi.fn(),
  updateQuotaForecastSettings: vi.fn(),
  getQuotaForecastDiagnostics: vi.fn(),
  copyToClipboard: vi.fn()
}))
vi.mock('@/api/admin/ops', () => ({ opsAPI: { getQuotaForecast, getQuotaForecastSettings, updateQuotaForecastSettings, getQuotaForecastDiagnostics } }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard }) }))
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

const diagnosticWindow = {
  raw: {
    used_percent: { type: 'number', value: '0' },
    window_minutes: { type: 'number', value: '10080' },
    reset_after_seconds: { type: 'number', value: '7200' },
    reset_at: { type: 'string', value: '2026-12-25T10:00:00Z' }
  },
  current: { observed_at: summary.as_of, issue: '' },
  stats: { samples: 100, valid_samples: 88, repeat_observed: 9, gaps_over_2h: 2, reset_shifts: 3, usage_decreases: 1, trend_pairs: 8 },
  codes: ['RESET_SHIFT']
}
const diagnostics = {
  generated_at: summary.as_of, settings: policy,
  history: { start_at: '2026-12-24T06:00:00Z', end_at: summary.as_of, recorded_slots: 100, expected_slots: 105, missing_slots: 5 },
  accounts: [{
    account_id: 39, status: 'active', raw_updated_at: { type: 'string', value: summary.as_of },
    five_hour: {
      ...diagnosticWindow, raw: { ...diagnosticWindow.raw, window_minutes: { type: 'number', value: '360' } },
      codes: ['WINDOW_MINUTES_INVALID'], current: { issue: 'invalid', observed_at: summary.as_of }
    },
    seven_day: diagnosticWindow,
    samples: [{ bucket_at: summary.as_of, as_of: summary.as_of, status: 'active', five_hour: {}, seven_day: { used_pp: 0 } }]
  }]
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
    getQuotaForecastDiagnostics.mockReset().mockResolvedValue(diagnostics)
    copyToClipboard.mockClear()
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
    await wrapper.get('[data-test="diagnostics"]').trigger('click')
    await flushPromises()
    expect(getQuotaForecastDiagnostics).toHaveBeenCalledTimes(1)
    expect(wrapper.text()).toContain('100/105')
    expect(wrapper.find('[data-test="count"]').exists()).toBe(false)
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
    const insufficient = {
      ...summary, state: 'insufficient', buffered: { first_gap_at: null },
      quality: { ...summary.quality, valid_hours_6: 0, valid_hours_24: 4, coverage_24h: 0.4, short_unknown_count: 1 },
      decision: { action: 'review', recommended_accounts: null, reason_codes: ['NO_HISTORY'] }
    }
    getQuotaForecast.mockResolvedValueOnce(insufficient).mockResolvedValueOnce({
      ...insufficient,
      accounts: [{ account_id: 7, status: 'active', outlook: 'insufficient', five_hour: { issue: 'invalid' }, seven_day: { used_pp: 1 } }]
    })
    const wrapper = renderCard()
    await flushPromises()
    expect(wrapper.find('[data-test="count"]').exists()).toBe(false)
    expect(wrapper.text()).toContain('周额度趋势的有效观测不足 18 小时')
    expect(wrapper.text()).toContain('40%')
    await wrapper.get('[data-test="expand"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('近 6h 有效 0 小时（需 4 小时），近 24h 有效 4 小时（需 18 小时）')
    expect(wrapper.text()).toContain('5h 风险未知')
    expect(wrapper.get('tbody tr').text()).toContain('7d 趋势观测不足')
    expect(wrapper.get('tbody tr').text()).toContain('读数无效')
    await wrapper.get('[data-test="expand"]').trigger('click')
    getQuotaForecast.mockResolvedValueOnce({ ...summary, decision: { action: 'urgent', recommended_accounts: 0, pre_arrival_gap_pp: 4.4 } })
    await wrapper.setProps({ manualRefreshToken: 1 })
    await flushPromises()
    expect(wrapper.get('[data-test="count"]').text()).toContain('0')
    expect(wrapper.text()).toContain('到货前缺口 4.40 pp')
  })

  it('distinguishes a missing 5h window from a real zero, retaining raw data and prior invalid samples', async () => {
    const unavailable = { used_pp: null, limit_pp: 100, observed_at: summary.as_of, reset_at: null, reset_after_seconds: null, issue: 'not_provided' }
    const validZero = { ...unavailable, used_pp: 0, reset_at: '2026-12-25T10:00:00Z', reset_after_seconds: 7200, issue: '' }
    const account = { status: 'active', remaining_pp: 64, seven_day: { used_pp: 36, limit_pp: 100 } }
    getQuotaForecast.mockResolvedValueOnce(summary).mockResolvedValueOnce({
      ...summary, quality: { ...summary.quality, short_unknown_count: 1 },
      accounts: [{ ...account, account_id: 39, five_hour: unavailable }, { ...account, account_id: 40, five_hour: validZero }]
    })
    const zero = { type: 'number', value: '0' }
    const source = diagnostics.accounts[0]
    const missing = {
      raw: { used_percent: zero, window_minutes: zero, reset_after_seconds: zero, reset_at: source.raw_updated_at },
      current: unavailable,
      stats: { ...diagnosticWindow.stats, valid_samples: 0, trend_pairs: 0 },
      codes: ['WINDOW_NOT_PROVIDED', 'NO_VALID_SAMPLES']
    }
    getQuotaForecastDiagnostics.mockResolvedValueOnce({
      ...diagnostics,
      accounts: [
        { ...source, five_hour: missing, samples: [{ ...source.samples[0], five_hour: { ...unavailable, issue: 'invalid' } }] },
        { ...source, account_id: 40, five_hour: { ...diagnosticWindow, raw: { ...diagnosticWindow.raw, window_minutes: { type: 'number', value: '300' } }, current: validZero, codes: [] } }
      ]
    })
    const wrapper = renderCard()
    await flushPromises()
    await wrapper.get('[data-test="expand"]').trigger('click')
    await flushPromises()
    const detail = wrapper.getComponent(OpsQuotaForecastDetails)
    const rows = detail.findAll('tbody tr')
    expect(rows[0].findAll('td')[3].text()).toBe('未提供有效窗口信息')
    expect(rows[0].findAll('td')[2].text()).toContain('36.00% / 100%')
    expect(rows[1].findAll('td')[3].text()).toContain('0.00% / 100%')
    expect(detail.text()).toContain('5h 风险未知')
    await wrapper.get('[data-test="diagnostics"]').trigger('click')
    await flushPromises()
    const [missingRow, validRow] = wrapper.getComponent(OpsQuotaForecastDiagnostics).findAll('section')
      .map(section => section.get('table tbody tr:last-child'))
    expect(missingRow.findAll('td').slice(0, 3).map(cell => cell.text())).toEqual(['0', '0', '0'])
    expect(missingRow.text()).toContain('未提供有效窗口信息')
    expect(validRow.text()).toContain('300')
    expect(validRow.text()).toContain('通过')
    expect(wrapper.text()).toContain('未提供有效的 5h 窗口信息，短期风险未知')
    expect(wrapper.text()).toContain('有效样本 0/100')
    expect(wrapper.get('details').text()).toContain('读数无效')
    await wrapper.get('[data-test="diagnostics-copy"]').trigger('click')
    expect(JSON.parse(copyToClipboard.mock.calls[0][0]).accounts[0].five_hour).toEqual(missing)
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

  it('loads local diagnostics only on demand, keeps them independent of report refreshes and exports only known fields', async () => {
    getQuotaForecast.mockRejectedValueOnce(new Error('report unavailable'))
    getQuotaForecastDiagnostics.mockResolvedValueOnce({
      ...diagnostics, accounts: [{ ...diagnostics.accounts[0], credentials: { secret: 'not-for-export' } }]
    })
    const wrapper = renderCard()
    await flushPromises()
    expect(getQuotaForecastDiagnostics).not.toHaveBeenCalled()
    await wrapper.get('[data-test="diagnostics"]').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('100/105')
    expect(wrapper.text()).toContain('5 个时段无批次')
    expect(wrapper.text()).toContain('候选差分对 8')
    expect(wrapper.text()).toContain('窗口分钟数未通过校验')
    expect(wrapper.text()).toContain('重置偏移超 5 分钟 3 次')
    expect(wrapper.text()).toContain('360')
    expect(wrapper.text()).toContain('2026-12-25T10:00:00Z')
    expect(wrapper.get('details summary').text()).toContain('1 条采样')
    await wrapper.get('[data-test="diagnostics-copy"]').trigger('click')
    expect(JSON.parse(copyToClipboard.mock.calls[0][0])).toEqual(diagnostics)
    vi.advanceTimersByTime(60_000)
    await wrapper.setProps({ refreshToken: 2, manualRefreshToken: 1 })
    await flushPromises()
    expect(getQuotaForecastDiagnostics).toHaveBeenCalledTimes(1)
    await wrapper.get('[data-test="diagnostics-refresh"]').trigger('click')
    await flushPromises()
    expect(getQuotaForecastDiagnostics).toHaveBeenCalledTimes(2)
  })

  it('isolates diagnostic failures, cancels on close and ignores a late response after reopening', async () => {
    getQuotaForecast.mockResolvedValue({ ...summary, state: 'off', mode: 'off' })
    let resolve!: (value: unknown) => void
    getQuotaForecastDiagnostics.mockRejectedValueOnce(new Error('offline'))
      .mockReturnValueOnce(new Promise(done => { resolve = done }))
    const wrapper = renderCard()
    await flushPromises()
    await wrapper.get('[data-test="diagnostics"]').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('诊断数据读取失败')
    expect(wrapper.text()).toContain('预测已关闭')
    expect(wrapper.get('[data-test="diagnostics-copy"]').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-test="diagnostics-refresh"]').trigger('click')
    await wrapper.get('[data-test="diagnostics-close"]').trigger('click')
    expect(getQuotaForecastDiagnostics.mock.calls[1][0].signal.aborted).toBe(true)
    await wrapper.get('[data-test="diagnostics"]').trigger('click')
    resolve({ ...diagnostics, accounts: [] })
    await flushPromises()
    expect(wrapper.text()).toContain('#39')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    await wrapper.setProps({ fullscreen: true })
    expect(wrapper.find('[data-test="diagnostics"]').exists()).toBe(false)
    expect(wrapper.find('[data-test="diagnostics-close"]').exists()).toBe(false)
    expect(getQuotaForecastDiagnostics.mock.calls[2][0].signal.aborted).toBe(true)
  })
})
