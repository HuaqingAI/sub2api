<script setup lang="ts">
import { onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useClipboard } from '@/composables/useClipboard'
import { opsAPI, type QuotaDiagnosticScalar, type QuotaForecastDiagnostics } from '@/api/admin/ops'
import { openAIPlanTypeLabel } from '@/utils/planType'
import { getBrowserTimeZone } from '@/utils/format'
import { formatDateTime } from '../utils/opsFormatters'

const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const data = shallowRef<QuotaForecastDiagnostics | null>(null)
const loading = ref(false)
const failed = ref(false)
const timezone = getBrowserTimeZone()
const windows = ['seven_day', 'five_hour'] as const
const windowLabel = { seven_day: '7d', five_hour: '5h' }
const prefix = 'admin.ops.forecast.diagnostics.'
let request: AbortController | undefined

async function load() {
  request?.abort()
  const current = new AbortController()
  request = current
  loading.value = true
  failed.value = false
  data.value = null
  try {
    const result = await opsAPI.getQuotaForecastDiagnostics({ signal: current.signal })
    if (!current.signal.aborted) data.value = result
  } catch {
    if (!current.signal.aborted) failed.value = true
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}

function close() {
  request?.abort()
  emit('close')
}

onMounted(load)
onUnmounted(() => request?.abort())

function raw(field: QuotaDiagnosticScalar) {
  if (field.value != null) return field.value
  return field.type === 'missing' ? '—' : '[' + field.type + ']'
}
function time(date: string | null) {
  return date ? formatDateTime(date) || '—' : '—'
}

// Only export diagnostic fields. Do not include future additions to the API by default.
const copyKeys = [
  'generated_at', 'settings', 'mode', 'group_id', 'plan_key', 'lead_hours', 'safety_percent', 'new_account_limit_pp',
  'scope_id', 'policy_id', 'updated_at', 'history', 'start_at', 'end_at', 'expected_slots', 'recorded_slots', 'missing_slots',
  'accounts', 'account_id', 'status', 'no_common_group', 'raw_updated_at', 'type', 'value', ...windows,
  'raw', 'used_percent', 'window_minutes', 'reset_after_seconds', 'reset_at', 'current', 'used_pp', 'limit_pp', 'observed_at',
  'issue', 'codes', 'stats', 'samples', 'valid_samples', 'repeat_observed', 'gaps_over_2h', 'reset_shifts', 'usage_decreases',
  'trend_pairs', 'bucket_at', 'as_of'
]
function copy() {
  if (data.value) void copyToClipboard(JSON.stringify(data.value, copyKeys, 2))
}
</script>

<template>
  <BaseDialog show width="extra-wide" :title="t(prefix + 'title')" @close="close">
    <div class="space-y-4 text-xs leading-5 text-gray-700 dark:text-gray-300" :aria-busy="loading">
      <p>{{ t(prefix + 'localOnly') }}</p>
      <p v-if="loading" role="status">{{ t('common.loading') }}</p>
      <p v-else-if="failed" role="alert" class="text-red-600 dark:text-red-400">{{ t(prefix + 'failed') }}</p>
      <template v-else-if="data">
        <div class="rounded-xl bg-gray-50 p-3 dark:bg-dark-700">
          <div class="flex flex-wrap items-center justify-between gap-x-4">
            <strong>
              {{ openAIPlanTypeLabel(data.settings.plan_key) }} ·
              {{ data.settings.group_id ? t('admin.ops.forecast.group', { id: data.settings.group_id }) : t('admin.ops.alertRules.form.allGroups') }}
              · {{ t('admin.ops.forecast.mode.' + data.settings.mode) }}
            </strong>
            <span>{{ t(prefix + 'generated') }} {{ time(data.generated_at) }} · {{ timezone }}</span>
          </div>
          <p class="mt-1 tabular-nums">
            {{ time(data.history.start_at) }} – {{ time(data.history.end_at) }} ·
            {{ t(prefix + 'slots', { recorded: data.history.recorded_slots, expected: data.history.expected_slots, missing: data.history.missing_slots }) }}
          </p>
          <p>{{ t(prefix + 'historyHint') }}</p>
        </div>
        <p v-if="!data.accounts.length">{{ t('admin.ops.forecast.state.empty') }}</p>
        <template v-else>
          <p>{{ t(prefix + 'windowHint') }}</p>
          <section v-for="account in data.accounts" :key="account.account_id" class="overflow-hidden rounded-xl border border-gray-200 dark:border-dark-600">
            <header class="flex flex-wrap items-center gap-x-4 gap-y-1 bg-gray-50 px-3 py-2 dark:bg-dark-700">
              <strong>#{{ account.account_id }} · {{ t('admin.ops.forecast.statuses.' + account.status) }}</strong>
              <span>{{ t(prefix + 'source') }} <code>{{ raw(account.raw_updated_at) }}</code></span>
              <span v-if="account.no_common_group" class="text-amber-700 dark:text-amber-300">{{ t('admin.ops.forecast.reason.NO_COMMON_GROUP') }}</span>
            </header>
            <div class="overflow-x-auto tabular-nums">
              <table class="min-w-full whitespace-nowrap text-left">
                <thead class="text-gray-500 dark:text-gray-400">
                  <tr>
                    <th v-for="key in ['window', 'minutes', 'rawUsed', 'seconds', 'reset', 'confirmed', 'validation']" :key="key" class="px-3 pt-2 font-medium">
                      {{ t(prefix + key) }}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="w in windows" :key="w">
                    <th class="px-3 py-1">{{ windowLabel[w] }}</th>
                    <td v-for="key in (['window_minutes', 'used_percent', 'reset_after_seconds', 'reset_at'] as const)" :key="key"
                      class="px-3 font-mono" :title="account[w].raw[key].type">
                      {{ raw(account[w].raw[key]) }}
                    </td>
                    <td class="px-3">{{ account[w].current.issue === 'not_provided' ? '—' : time(account[w].current.observed_at) }}</td>
                    <td class="px-3">
                      <span v-if="account[w].current.issue === 'not_provided'" class="text-gray-500 dark:text-gray-400">{{ t('admin.ops.forecast.issue.not_provided') }}</span>
                      <span v-else-if="account[w].current.issue" class="text-amber-700 dark:text-amber-300">{{ t('admin.ops.forecast.issue.' + account[w].current.issue) }}</span>
                      <span v-else class="text-emerald-700 dark:text-emerald-300">{{ t(prefix + 'valid') }}</span>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div class="grid gap-2 p-3 lg:grid-cols-2">
              <div v-for="w in windows" :key="w" class="rounded-lg bg-gray-50 px-3 py-2 dark:bg-dark-700/60">
                <strong>{{ windowLabel[w] }} · {{ t(prefix + 'statistics', account[w].stats) }}</strong>
                <p>{{ t(prefix + 'changes', account[w].stats) }}</p>
                <p v-if="account[w].codes?.length" class="text-amber-700 dark:text-amber-300">
                  {{ account[w].codes.map(code => t(prefix + 'codes.' + code)).join(' · ') }}
                </p>
              </div>
            </div>
            <details v-if="account.samples?.length" class="px-3 pb-3">
              <summary class="cursor-pointer font-medium text-primary-600 dark:text-primary-400">
                {{ t(prefix + 'latest', { count: account.samples.length }) }}
              </summary>
              <div class="mt-2 overflow-x-auto">
                <table class="min-w-full whitespace-nowrap text-left tabular-nums">
                  <thead class="text-gray-500 dark:text-gray-400">
                    <tr>
                      <th v-for="key in ['sampleTime', 'window', 'used', 'seconds', 'confirmed', 'resolved', 'validation']" :key="key" class="pr-3 font-medium">{{ t(prefix + key) }}</th>
                    </tr>
                  </thead>
                  <tbody v-for="sample in account.samples" :key="sample.bucket_at" class="border-t border-gray-100 dark:border-dark-700">
                    <tr v-for="(w, i) in windows" :key="w">
                      <td v-if="i === 0" rowspan="2" class="pr-3">
                        {{ time(sample.as_of) }}
                        <p>{{ t('admin.ops.forecast.statuses.' + sample.status) }}</p>
                      </td>
                      <th class="pr-3 font-medium">{{ windowLabel[w] }}</th>
                      <td class="pr-3">{{ sample[w].used_pp ?? '—' }}</td>
                      <td class="pr-3">{{ sample[w].reset_after_seconds ?? '—' }}</td>
                      <td class="pr-3">{{ sample[w].issue === 'not_provided' ? '—' : time(sample[w].observed_at) }}</td>
                      <td class="pr-3">{{ time(sample[w].reset_at) }}</td>
                      <td>{{ sample[w].issue ? t('admin.ops.forecast.issue.' + sample[w].issue) : t(prefix + 'valid') }}</td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </details>
          </section>
        </template>
      </template>
    </div>
    <template #footer>
      <div class="flex flex-wrap justify-end gap-2">
        <button class="btn btn-secondary" data-test="diagnostics-refresh" :disabled="loading" @click="load">{{ t('common.refresh') }}</button>
        <button class="btn btn-secondary" data-test="diagnostics-copy" :disabled="!data" @click="copy">{{ t(prefix + 'copy') }}</button>
        <button class="btn btn-primary" data-test="diagnostics-close" @click="close">{{ t('common.close') }}</button>
      </div>
    </template>
  </BaseDialog>
</template>
