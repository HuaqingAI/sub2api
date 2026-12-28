<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { opsAPI, type QuotaForecastReport } from '@/api/admin/ops'
import { openAIPlanTypeLabel } from '@/utils/planType'
import { formatDateTimeToMinute, getBrowserTimeZone } from '@/utils/format'
import OpsQuotaForecastSettings from './OpsQuotaForecastSettings.vue'
import OpsQuotaForecastDetails from './OpsQuotaForecastDetails.vue'
import OpsQuotaForecastDiagnostics from './OpsQuotaForecastDiagnostics.vue'

const props = defineProps<{
  groupId: number | null
  refreshToken: number
  manualRefreshToken: number
  fullscreen?: boolean
}>()
const emit = defineEmits<{ 'open-rules': [] }>()
const { t } = useI18n()
const report = ref<QuotaForecastReport | null>(null)
const expanded = ref(false)
const settingsOpen = ref(false)
const diagnosticsOpen = ref(false)
const loading = ref(false)
const failed = ref(false)
const timezone = getBrowserTimeZone()
const invalidated = ref(false)
let validTimer: ReturnType<typeof setTimeout> | undefined
let request: AbortController | undefined
let lastRequest = 0

function cancel() {
  request?.abort()
  loading.value = false
}

async function load() {
  cancel()
  lastRequest = Date.now()
  const current = new AbortController()
  request = current
  loading.value = true
  failed.value = false
  try {
    const data = await opsAPI.getQuotaForecast(expanded.value, { signal: current.signal })
    if (current.signal.aborted) return
    report.value = data
    if (data.state === 'off') expanded.value = false
    // Invalidate a displayed recommendation once. Only the server can issue a replacement.
    clearTimeout(validTimer)
    invalidated.value = false
    if (data.state !== 'off' && data.state !== 'stale' && data.as_of && !data.as_of.startsWith('0001-')) {
      const deadline = Date.parse(data.decision.order_by ?? '')
      const until = Date.parse(data.valid_until)
      const end = deadline >= Date.parse(data.as_of) && data.decision.recommended_accounts != null
        ? Math.min(until, deadline) : until
      const remaining = end - Date.now()
      if (remaining <= 0) invalidated.value = true
      else if (Number.isFinite(remaining)) validTimer = setTimeout(() => { invalidated.value = true }, remaining)
    }
  } catch {
    if (!current.signal.aborted) {
      failed.value = true
      report.value = null
    }
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}

function toggleDetails() {
  expanded.value = !expanded.value
  if (expanded.value) void load()
  else cancel()
}

function saved() {
  settingsOpen.value = false
  report.value = null
  expanded.value = false
  void load()
}

watch(() => props.refreshToken, () => {
  if (Date.now() - lastRequest >= 60_000) void load()
})
watch(() => props.manualRefreshToken, load)
watch(() => props.fullscreen, fullscreen => {
  if (fullscreen) diagnosticsOpen.value = false
})
watch(() => props.groupId, load, { immediate: true })
onUnmounted(() => {
  cancel()
  clearTimeout(validTimer)
})

const state = computed(() => invalidated.value ? 'stale' : report.value?.state)
const hasSnapshot = computed(() => report.value?.as_of && !report.value.as_of.startsWith('0001-'))
const groupName = computed(() => report.value?.scope.group_id
  ? t('admin.ops.forecast.group', { id: report.value.scope.group_id }) : t('admin.ops.alertRules.form.allGroups'))
const title = computed(() => {
  const decision = report.value?.decision
  if (!decision || state.value !== 'ready') return t('admin.ops.forecast.state.' + state.value)
  if (decision.action === 'none' && (report.value?.short_risk || report.value?.blocked_risk || report.value?.supply.no_supply)) {
    return t('admin.ops.forecast.shortWarning')
  }
  return t('admin.ops.forecast.action.' + decision.action)
})
const tone = computed(() => {
  const r = report.value
  if (state.value === 'stale') return 'text-amber-700 dark:text-amber-300'
  if (r?.supply.no_supply || r?.short_risk || r?.blocked_risk || r?.decision.action === 'urgent') return 'text-red-600 dark:text-red-400'
  if (state.value !== 'ready') return 'text-gray-600 dark:text-gray-300'
  return r?.decision.action === 'none' ? 'text-emerald-700 dark:text-emerald-400' : 'text-amber-700 dark:text-amber-300'
})
const stats = computed(() => {
  const r = report.value
  if (!r) return []
  return [
    ['accounts', r.supply.available_count + ' / ' + r.scope.account_count],
    ['available', r.supply.available_pp.toFixed(2) + ' pp'],
    ['pending', r.supply.pending_pp.toFixed(2) + ' pp'],
    ['unknown', r.quality.unknown_count],
    ['coverage', r.quality.coverage_24h == null ? '—' : Math.round(r.quality.coverage_24h * 100) + '%'],
    ['resets', r.supply.resets_24h]
  ] as const
})
</script>

<template>
  <section class="rounded-3xl bg-white p-5 text-sm shadow-sm ring-1 ring-gray-900/5 dark:bg-dark-800 dark:text-gray-200 dark:ring-dark-700" :aria-busy="loading">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2">
        <h3 class="flex items-center gap-2 font-bold text-gray-900 dark:text-white">
          <Icon name="chart" size="sm" class="text-primary-500" />
          {{ t('admin.ops.forecast.title') }}
        </h3>
        <span v-if="report && state !== 'off'" class="rounded-md bg-gray-100 px-2 py-1 text-xs dark:bg-dark-700">
          {{ openAIPlanTypeLabel(report.scope.plan_key) }} · {{ groupName }}
        </span>
        <span v-if="report?.mode === 'observe'" class="text-xs text-sky-700 dark:text-sky-300">{{ t('admin.ops.forecast.observing') }}</span>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <button v-if="!fullscreen && report && state !== 'off'" class="btn btn-sm btn-secondary" @click="emit('open-rules')">
          {{ t('admin.ops.alertRules.title') }}
        </button>
        <button v-if="!fullscreen" class="btn btn-sm btn-secondary" data-test="diagnostics" @click="diagnosticsOpen = true">
          {{ t('admin.ops.forecast.diagnostics.title') }}
        </button>
        <button v-if="!fullscreen" class="btn btn-sm btn-secondary" data-test="configure" @click="settingsOpen = true">
          {{ t('admin.ops.forecast.configure') }}
        </button>
        <button v-if="report && state !== 'off' && state !== 'stale' && hasSnapshot" class="btn btn-sm btn-secondary gap-1" data-test="expand"
          :aria-expanded="expanded" @click="toggleDetails">
          {{ t(expanded ? 'admin.ops.forecast.collapse' : 'admin.ops.forecast.expand') }}
          <Icon :name="expanded ? 'chevronUp' : 'chevronDown'" size="xs" />
        </button>
        <button class="btn btn-sm btn-secondary" :disabled="loading" :aria-label="t('common.refresh')" @click="load">
          <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
        </button>
      </div>
    </header>
    <p v-if="failed" role="alert" class="mt-3 text-xs text-red-600">{{ t('admin.ops.forecast.loadFailed') }}</p>
    <p v-else-if="!report" class="mt-3 text-xs text-gray-500">{{ t('common.loading') }}</p>
    <template v-else>
      <p v-if="state !== 'off' && groupId != null && groupId !== report.scope.group_id"
        class="mt-3 rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-800 dark:bg-amber-900/30 dark:text-amber-300">
        {{ t('admin.ops.forecast.scopeMismatch', { scope: groupName, id: groupId }) }}
      </p>
      <div class="mt-3 flex flex-wrap items-baseline gap-x-4 gap-y-1" :class="tone" aria-live="polite">
        <strong class="font-semibold">{{ title }}</strong>
        <template v-if="state === 'ready'">
          <strong v-if="report.decision.recommended_accounts != null" data-test="count">
            {{ t('admin.ops.forecast.count', { count: report.decision.recommended_accounts }) }}
          </strong>
          <strong v-if="report.decision.order_by && report.decision.recommended_accounts != null && Date.parse(report.decision.order_by) >= Date.parse(report.as_of)">
            {{ t('admin.ops.forecast.deadline', { time: formatDateTimeToMinute(report.decision.order_by) }) }}
          </strong>
          <span v-if="report.decision.pre_arrival_gap_pp > 0">{{ t('admin.ops.forecast.preArrival', { gap: report.decision.pre_arrival_gap_pp.toFixed(2) }) }}</span>
        </template>
        <span v-if="state !== 'stale' && report.decision.min_accounts != null && report.decision.max_accounts != null">
          {{ t('admin.ops.forecast.range', { min: report.decision.min_accounts, max: report.decision.max_accounts }) }}
        </span>
      </div>
      <template v-if="state !== 'off' && state !== 'stale'">
        <p v-if="report.scope.unknown_plan_count" class="mt-2 text-xs text-amber-700 dark:text-amber-300">
          {{ t('admin.ops.forecast.excluded', { count: report.scope.unknown_plan_count }) }}
        </p>
        <div v-if="report.decision.reason_codes?.length" class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-gray-600 dark:text-gray-300">
          <span v-for="reason in report.decision.reason_codes" :key="reason">{{ t('admin.ops.forecast.reason.' + reason) }}</span>
        </div>
        <dl v-if="hasSnapshot" class="mt-4 grid grid-cols-2 gap-3 border-t border-gray-100 pt-3 tabular-nums dark:border-dark-700 sm:grid-cols-3 lg:grid-cols-6">
          <div v-for="[key, value] in stats" :key="key">
            <dt class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.ops.forecast.' + key) }}</dt>
            <dd class="mt-1 font-semibold">{{ value }}</dd>
          </div>
        </dl>
        <p v-if="report.buffered.first_gap_at" class="mt-3 text-xs text-amber-700 dark:text-amber-300">
          {{ t('admin.ops.forecast.firstGap', { time: formatDateTimeToMinute(report.buffered.first_gap_at), gap: report.buffered.unserved_pp.toFixed(2) }) }}
        </p>
      </template>
      <p v-if="hasSnapshot && state !== 'off'" class="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-gray-500 dark:text-gray-400">
        <span v-if="report.quality.confidence && state !== 'stale'">{{ t('admin.ops.forecast.confidence.' + report.quality.confidence) }}</span>
        <span>{{ t('admin.ops.forecast.generated') }} {{ formatDateTimeToMinute(report.generated_at) }}</span>
        <span>{{ t('admin.ops.forecast.observed') }} {{ formatDateTimeToMinute(report.quality.last_observed_at) || '—' }}</span>
        <span>{{ timezone }}</span>
      </p>
      <template v-if="expanded && state !== 'off' && state !== 'stale'">
        <p v-if="loading && !report.accounts" class="pt-4 text-xs">{{ t('common.loading') }}</p>
        <OpsQuotaForecastDetails v-else :report="report" />
      </template>
    </template>
    <OpsQuotaForecastSettings v-if="settingsOpen && !fullscreen" :report="report" @close="settingsOpen = false" @saved="saved" />
    <OpsQuotaForecastDiagnostics v-if="diagnosticsOpen && !fullscreen" @close="diagnosticsOpen = false" />
  </section>
</template>
