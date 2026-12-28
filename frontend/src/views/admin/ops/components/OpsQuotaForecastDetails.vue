<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Line } from 'vue-chartjs'
import { CategoryScale, Chart as ChartJS, Legend, LinearScale, LineElement, PointElement, Tooltip, type ChartOptions, type Plugin } from 'chart.js'
import type { QuotaForecastAccount, QuotaForecastReport } from '@/api/admin/ops'
import { formatHistoryLabel } from '../utils/opsFormatters'

ChartJS.register(CategoryScale, Legend, LinearScale, LineElement, PointElement, Tooltip)

const props = defineProps<{ report: QuotaForecastReport }>()
const { t } = useI18n()
const horizon = ref(48)
const ranges = [48, 168]
const rateKeys = ['h6', 'h24', 'h72', 'h168'] as const
const windows = ['seven_day', 'five_hour'] as const
const scenarios = ['base', 'buffered'] as const
const hours = computed(() => props.report.timeline?.slice(0, horizon.value) ?? [])
const gaps = computed(() => {
  const end = Date.parse(hours.value[hours.value.length - 1]?.end_at ?? '')
  return props.report.gaps?.filter(g => !Number.isFinite(end) || Date.parse(g.start_at) < end) ?? []
})
const time = (date?: string | null) => date ? formatHistoryLabel(date, '168h') || '—' : '—'
const number = (value?: number | null) => value == null ? '—' : value.toFixed(2)

function priority(a: QuotaForecastAccount): number {
  if (a.seven_day.issue || a.remaining_pp == null || ['unknown_block', 'identity_conflict', 'duplicate'].includes(a.status)) return 0
  if (a.outlook === 'early_limit' || a.short_limit_at) return 1
  return a.outlook === 'expiry_first' ? 2 : 3
}
const deadline = (a: QuotaForecastAccount) => Math.min(...[a.end_at, a.estimated_limit_at, a.short_limit_at].map(d => d ? Date.parse(d) : Infinity))
const accounts = computed(() => [...(props.report.accounts ?? [])].sort((a, b) =>
  priority(a) - priority(b) || deadline(a) - deadline(b) || a.account_id - b.account_id))

const data = computed(() => ({
  labels: [time(hours.value[0]?.start_at), ...hours.value.map(h => time(h.end_at))],
  datasets: scenarios.map((key, index) => ({
    label: t('admin.ops.forecast.scenario.' + key),
    data: [props.report.supply.available_pp + props.report.supply.pending_pp, ...hours.value.map(h => h[`${key}_balance_pp`])],
    borderColor: index ? '#d97706' : '#0d9488',
    borderDash: index ? [5, 3] : [],
    borderWidth: 2,
    pointRadius: [0, ...hours.value.map(h => h.reset_count || h.expiry_count ? 4 : 0)],
    pointBackgroundColor: ['transparent', ...hours.value.map(h => h.expiry_count ? '#e11d48' : '#0d9488')]
  }))
}))

// Map the exact event interval to pixels, including gaps that start inside an hour.
const gapOverlay: Plugin<'line'> = {
  id: 'quotaForecastGaps',
  beforeDatasetsDraw({ ctx, chartArea: { left, right, top, bottom } }) {
    const start = Date.parse(hours.value[0]?.start_at ?? '')
    const duration = Date.parse(hours.value[hours.value.length - 1]?.end_at ?? '') - start
    if (!(duration > 0)) return
    const x = (date: string) => Math.max(left, Math.min(right, left + (Date.parse(date) - start) / duration * (right - left)))
    ctx.save()
    ctx.fillStyle = 'rgba(244,63,94,0.14)'
    for (const gap of gaps.value) ctx.fillRect(x(gap.start_at), top, Math.max(1, x(gap.end_at) - x(gap.start_at)), bottom - top)
    ctx.restore()
  }
}

const options = computed<ChartOptions<'line'>>(() => ({
  animation: false,
  responsive: true,
  maintainAspectRatio: false,
  interaction: { mode: 'index', intersect: false },
  scales: {
    x: { grid: { display: false }, ticks: { maxTicksLimit: 7, maxRotation: 0 } },
    y: { beginAtZero: true, title: { display: true, text: 'pp' } }
  },
  plugins: {
    legend: { position: 'bottom' },
    tooltip: {
      callbacks: {
        label: item => item.dataset.label + ' · ' + number(item.parsed.y) + ' pp',
        afterBody: items => {
          const h = hours.value[items[0].dataIndex - 1]
          return h ? [
            t('admin.ops.forecast.demand', { base: number(h.base_demand_pp), buffered: number(h.buffered_demand_pp) }),
            t('admin.ops.forecast.events', { resets: h.reset_count, expiries: h.expiry_count })
          ] : []
        }
      }
    }
  }
}))
</script>

<template>
  <div class="mt-4 space-y-4 border-t border-gray-100 pt-4 text-xs dark:border-dark-700">
    <div class="flex flex-wrap gap-x-5 gap-y-2 text-gray-600 dark:text-gray-300">
      <strong>{{ t('admin.ops.forecast.rates') }}</strong>
      <span v-for="key in rateKeys" :key="key">{{ key.slice(1) }}h · {{ number(report.demand_pp_per_hour[key]) }}</span>
      <span>{{ t('admin.ops.forecast.samples', { short: report.quality.valid_hours_6, day: report.quality.valid_hours_24 }) }}</span>
      <span>{{ t('admin.ops.forecast.effective', { limit: number(report.supply.new_account_limit_pp) }) }}</span>
    </div>
    <p class="text-gray-500 dark:text-gray-400">{{ t('admin.ops.forecast.coverageHint') }}</p>
    <template v-if="hours.length">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h4 class="font-semibold">{{ t('admin.ops.forecast.curve') }}</h4>
        <div class="flex rounded-lg bg-gray-100 p-1 dark:bg-dark-700">
          <button v-for="range in ranges" :key="range" class="rounded-md px-3 py-1 font-medium"
            :class="{ 'bg-white shadow-sm dark:bg-dark-800': horizon === range }" :aria-pressed="horizon === range" @click="horizon = range">
            {{ t(range === 48 ? 'admin.ops.forecast.next48' : 'admin.ops.forecast.next7') }}
          </button>
        </div>
      </div>
      <div class="h-56">
        <Line :data="data" :options="options" :plugins="[gapOverlay]" />
      </div>
      <p class="text-gray-500 dark:text-gray-400">{{ t('admin.ops.forecast.legend') }}</p>
      <div class="grid gap-2 sm:grid-cols-2">
        <div v-for="key in scenarios" :key="key" class="rounded-xl bg-gray-50 p-3 leading-5 dark:bg-dark-700">
          <strong>{{ t('admin.ops.forecast.scenario.' + key) }} · 7d</strong>
          <p>{{ t('admin.ops.forecast.scenarioSummary', { time: time(report[key].first_gap_at), gap: number(report[key].unserved_pp), count: report[key].recommended_accounts ?? '—' }) }}</p>
        </div>
      </div>
    </template>
    <ul v-if="gaps.length" class="max-h-40 overflow-y-auto rounded-xl bg-rose-50 p-3 text-rose-800 dark:bg-rose-900/20 dark:text-rose-200">
      <li v-for="(gap, index) in gaps" :key="index" class="flex flex-wrap gap-x-3 py-1 tabular-nums">
        <strong>{{ t('admin.ops.forecast.scenario.' + gap.scenario) }}</strong>
        <span>{{ time(gap.start_at) }} – {{ time(gap.end_at) }}</span>
        <span>{{ number(gap.unserved_pp) }} pp</span>
        <span v-if="gap.reason">{{ t('admin.ops.forecast.reason.' + gap.reason) }}</span>
      </li>
    </ul>
    <div class="flex flex-wrap justify-between gap-2">
      <h4 class="font-semibold">{{ t('admin.ops.forecast.pool', { shared: report.scope.shared_count, stale: report.quality.stale_count }) }}</h4>
      <RouterLink to="/admin/accounts" class="font-medium text-primary-600 dark:text-primary-400">{{ t('admin.ops.forecast.verify') }} →</RouterLink>
    </div>
    <p v-if="report.quality.short_unknown_count > 0" class="text-gray-500 dark:text-gray-400">
      {{ t('admin.ops.forecast.shortUnknown', { unknown: report.quality.short_unknown_count }) }}
    </p>
    <div v-if="accounts.length" class="max-h-96 overflow-auto rounded-xl border border-gray-100 dark:border-dark-700">
      <table class="min-w-full whitespace-nowrap text-left tabular-nums">
        <thead class="sticky top-0 bg-gray-50 text-gray-600 dark:bg-dark-900 dark:text-gray-300">
          <tr>
            <th v-for="key in ['account', 'status', 'week', 'short', 'budget', 'limitAt', 'restore', 'observations']" :key="key" class="p-3 font-medium">
              {{ t('admin.ops.forecast.' + key) }}
            </th>
          </tr>
        </thead>
        <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
          <tr v-for="account in accounts" :key="account.account_id">
            <td class="p-3">
              <RouterLink to="/admin/accounts" class="font-semibold text-primary-600 dark:text-primary-400">#{{ account.account_id }}</RouterLink>
              <p v-if="account.shared" class="mt-1 text-gray-500">{{ t('admin.ops.forecast.shared') }}</p>
            </td>
            <td class="p-3">
              {{ t('admin.ops.forecast.statuses.' + account.status) }}
              <p v-if="account.outlook" class="mt-1 text-gray-500 dark:text-gray-400">{{ t('admin.ops.forecast.outlook.' + account.outlook) }}</p>
            </td>
            <td v-for="w in windows" :key="w" class="p-3">
              <span v-if="account[w].issue === 'not_provided'" class="text-gray-500 dark:text-gray-400">
                {{ t('admin.ops.forecast.issue.not_provided') }}
              </span>
              <template v-else>
                {{ account[w].used_pp == null ? '—' : number(account[w].used_pp) + '%' }} / {{ account[w].limit_pp }}%
                <div class="mt-1 text-gray-500 dark:text-gray-400">{{ time(account[w].reset_at) }}</div>
                <div v-if="account[w].issue" class="text-amber-600 dark:text-amber-400">{{ t('admin.ops.forecast.issue.' + account[w].issue) }}</div>
              </template>
            </td>
            <td class="p-3">{{ number(account.remaining_pp) }} / {{ number(account.daily_budget_pp) }}</td>
            <td class="p-3">{{ time(account.estimated_limit_at) }}<p class="mt-1">{{ time(account.short_limit_at) }}</p></td>
            <td class="p-3">{{ time(account.resume_at) }}<p class="mt-1">{{ time(account.end_at) }}</p></td>
            <td class="p-3">
              {{ time(account.seven_day.observed_at) }}
              <p class="mt-1">{{ account.five_hour.issue === 'not_provided' ? '—' : time(account.five_hour.observed_at) }}</p>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p class="text-gray-500 dark:text-gray-400">{{ t('admin.ops.forecast.units') }}</p>
  </div>
</template>
