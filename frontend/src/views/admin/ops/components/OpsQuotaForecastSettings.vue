<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select, { type SelectOption } from '@/components/common/Select.vue'
import { groupsAPI } from '@/api/admin/groups'
import { opsAPI, type QuotaForecastPolicy, type QuotaForecastReport } from '@/api/admin/ops'
import { extractApiErrorMessage } from '@/utils/apiError'
import { openAIPlanTypeLabel } from '@/utils/planType'

const props = defineProps<{ report: QuotaForecastReport | null }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const loading = ref(true)
const saving = ref(false)
const error = ref('')
const groupError = ref(false)
const policy = ref<QuotaForecastPolicy | null>(null)
const groups = ref<SelectOption[]>([])
const controller = new AbortController()
const planOptions = ['pro', 'prolite', 'promax', 'plus'].map(value => ({ value, label: openAIPlanTypeLabel(value) }))
const modeOptions = computed(() => ['off', 'observe', 'live'].map(value => ({ value, label: t('admin.ops.forecast.mode.' + value) })))
const groupOptions = computed(() => {
  const options = [{ value: null, label: t('admin.ops.alertRules.form.allGroups') }, ...groups.value]
  const id = policy.value?.group_id
  if (id && !groups.value.some(group => group.value === id)) {
    options.push({ value: id, label: t('admin.ops.forecast.group', { id }), disabled: true })
  }
  return options
})

const matchingCount = computed(() => {
  const report = props.report
  if (!report?.as_of || report.as_of.startsWith('0001-') || report.state === 'off' || report.state === 'stale') return null
  return report.scope.plan_key === policy.value?.plan_key && report.scope.group_id === policy.value?.group_id
    ? report.scope.account_count : null
})

const valid = computed(() => {
  const p = policy.value
  return p && [p.lead_hours, p.safety_percent, p.new_account_limit_pp].every(Number.isFinite)
    && p.lead_hours >= 0 && p.lead_hours <= 168 && p.safety_percent >= 0 && p.safety_percent <= 100
    && p.new_account_limit_pp > 0 && p.new_account_limit_pp <= 100
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    const { mode, group_id, plan_key, lead_hours, safety_percent, new_account_limit_pp } =
      await opsAPI.getQuotaForecastSettings({ signal: controller.signal })
    if (!controller.signal.aborted) {
      policy.value = { mode, group_id, plan_key, lead_hours, safety_percent, new_account_limit_pp }
    }
  } catch {
    error.value = t('admin.ops.forecast.loadFailed')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void load()
  // A deleted group or unavailable group list must not prevent turning the forecast off.
  groupsAPI.getAll('openai').then(rows => {
    if (!controller.signal.aborted) groups.value = rows.map(g => ({ value: g.id, label: g.name + ' · #' + g.id }))
  }).catch(() => { groupError.value = true })
})
onUnmounted(() => controller.abort())

async function save() {
  if (saving.value || !policy.value || !valid.value) return
  saving.value = true
  error.value = ''
  try {
    await opsAPI.updateQuotaForecastSettings({ ...policy.value })
    emit('saved')
  } catch (e) {
    error.value = extractApiErrorMessage(e, t('admin.ops.forecast.saveFailed'))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <BaseDialog show :title="t('admin.ops.forecast.configure')" @close="!saving && emit('close')">
    <p v-if="loading" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
    <fieldset v-else-if="policy" :disabled="saving" class="grid gap-4 text-sm dark:text-gray-200 sm:grid-cols-2">
      <div class="sm:col-span-2">
        <label class="input-label">{{ t('admin.ops.forecast.modeTitle') }}</label>
        <Select v-model="policy.mode" :options="modeOptions" />
        <p class="mt-2 text-xs text-gray-500 dark:text-gray-400">{{ t('admin.ops.forecast.modeHint') }}</p>
      </div>
      <div>
        <label class="input-label">{{ t('admin.ops.forecast.plan') }}</label>
        <Select v-model="policy.plan_key" :options="planOptions" />
      </div>
      <div>
        <label class="input-label">{{ t('admin.ops.forecast.primaryGroup') }}</label>
        <Select v-model="policy.group_id" :options="groupOptions" searchable />
        <p v-if="groupError" class="mt-1 text-xs text-amber-600">{{ t('admin.ops.forecast.groupError') }}</p>
      </div>
      <p class="rounded-lg bg-gray-50 p-3 text-xs leading-5 text-gray-600 dark:bg-dark-700 dark:text-gray-300 sm:col-span-2">
        {{ matchingCount == null ? t('admin.ops.forecast.waitForCount') : t('admin.ops.forecast.matching', { count: matchingCount }) }}
        {{ t('admin.ops.forecast.scopeHint') }}
      </p>
      <label>
        <span class="input-label">{{ t('admin.ops.forecast.lead') }}</span>
        <input v-model.number="policy.lead_hours" type="number" class="input" min="0" max="168" step="any" required />
      </label>
      <label>
        <span class="input-label">{{ t('admin.ops.forecast.margin') }}</span>
        <input v-model.number="policy.safety_percent" type="number" class="input" min="0" max="100" step="any" required />
      </label>
      <label class="sm:col-span-2">
        <span class="input-label">{{ t('admin.ops.forecast.limit') }}</span>
        <input v-model.number="policy.new_account_limit_pp" type="number" class="input" min="0" max="100" step="any" required />
        <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">{{ t('admin.ops.forecast.limitHint') }}</span>
      </label>
      <p v-if="!valid" class="text-xs text-red-600 sm:col-span-2">{{ t('admin.ops.forecast.invalid') }}</p>
    </fieldset>
    <p v-if="error" role="alert" class="mt-3 text-sm text-red-600">{{ error }}</p>
    <template #footer>
      <div class="flex justify-end gap-2">
        <button class="btn btn-secondary" :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button v-if="!loading && !policy" class="btn btn-primary" @click="load">{{ t('common.refresh') }}</button>
        <button v-else class="btn btn-primary" :disabled="saving || !valid" @click="save">
          {{ t(saving ? 'common.saving' : 'common.save') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>
