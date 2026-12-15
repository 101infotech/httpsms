<script setup lang="ts">
import {
  mdiAccountGroupOutline,
  mdiAlertCircleOutline,
  mdiArrowLeft,
  mdiCalendarClock,
  mdiCancel,
  mdiClockOutline,
  mdiMicrosoftExcel,
  mdiOpenInNew,
  mdiRefresh,
  mdiSendCheck,
  mdiShieldCheckOutline,
  mdiTextBoxMultipleOutline,
  mdiTextBoxOutline,
} from '@mdi/js'
import { parsePhoneNumberFromString } from 'libphonenumber-js'
import type { CountryCode } from 'libphonenumber-js'
import type {
  EntitiesAudienceCheck,
  EntitiesBulkMessage,
  EntitiesContact,
  EntitiesPhone,
} from '~~/shared/types/api'
import { ErrorMessages } from '~/utils/errors'
import { getApiErrorMessage, toApiError } from '~/utils/api-error'
import {
  BULK_BATCH_SIZE,
  bulkBatchPlan,
  campaignFailedCount,
  cleanCampaignName,
  formatDuration,
} from '~/utils/campaign'
import capitalize from '~/utils/capitalize'
import { useTemplatesStore } from '~/stores/templates'
import {
  audienceReasons,
  audienceSummary,
  mergeAudienceChecks,
} from '~/utils/audience-check'
import {
  composeTemplate,
  hasTemplateVariables,
  renderTemplate,
  smsLength,
  templateDataFor,
  templateKindTitle,
  unknownTemplateVariables,
} from '~/utils/sms-template'

definePageMeta({
  middleware: ['auth'],
})

useHead({
  title: 'Send Bulk Messages - Saubhagya SMS',
})

const BULK_SEND_CHUNK_SIZE = 1000
// The guardrail check accepts up to 20,000 numbers per request.
const AUDIENCE_CHECK_CHUNK_SIZE = 20000
const CAMPAIGN_PAGE_SIZE = 20

const { mdAndUp } = useVDisplay()
const authStore = useAuthStore()
const notificationsStore = useNotificationsStore()
const phonesStore = usePhonesStore()
const contactsStore = useContactsStore()
const templatesStore = useTemplatesStore()
const route = useRoute()
const { formatTimestamp } = useFilters()
const { useApi } = useApiComposable()

const tab = ref<'compose' | 'upload'>('compose')
const formFile = ref<File | null>(null)
const loading = ref(true)
const loadingHistory = ref(true)
const loadingMoreCampaigns = ref(false)
const errorTitle = ref('')
const errorMessages = ref(new ErrorMessages())
const campaigns = ref<EntitiesBulkMessage[]>([])
const hasMoreCampaigns = ref(false)
const resendCampaign = ref<EntitiesBulkMessage | null>(null)
const resendDialog = ref(false)
const resending = ref(false)
let campaignSkip = 0

const composeFrom = ref('')
const selectedGroups = ref<string[]>([])
const selectedSegments = ref<string[]>([])
const optedOutSkipped = ref(0)
const typedNumbers = ref('')
const composeContent = ref('')
const selectedTemplateId = ref<string | null>(null)
const groupPhoneNumbers = ref<string[]>([])
// Saved contacts of the group and segment recipients, by phone number, used
// to preview personalized messages. The server fills them in when sending.
const recipientContacts = ref(new Map<string, EntitiesContact>())
const resolvingGroups = ref(false)
const sendingCompose = ref(false)
const sendProgress = ref(0)
const confirmSendDialog = ref(false)
const lastRequestId = ref('')

let resolveGroupsGeneration = 0

// Send guardrails: the server says who may get this message and why others
// are left out (opted out, wrong stage, already got the template, messaged
// in the last 7 days). Sending uses the allowed list.
const audienceCheck = ref<EntitiesAudienceCheck | null>(null)
const audienceCheckKey = ref('')
const checkingAudience = ref(false)
const ignoreCap = ref(false)
let audienceGeneration = 0
let audienceTimer: ReturnType<typeof setTimeout> | undefined

const resendOpenCount = computed(() =>
  resendCampaign.value ? campaignFailedCount(resendCampaign.value) : 0,
)

const phoneItems = computed(() =>
  phonesStore.phones.map((phone: EntitiesPhone) => ({
    title: phonesStore.phoneLabel(phone),
    value: phone.phone_number,
  })),
)

const selectedPhone = computed<EntitiesPhone | null>(
  () =>
    phonesStore.phones.find(
      (phone) => phone.phone_number === composeFrom.value,
    ) ?? null,
)

const fromLabel = computed(() =>
  selectedPhone.value
    ? phonesStore.phoneLabel(selectedPhone.value)
    : composeFrom.value,
)

const groupItems = computed(() =>
  contactsStore.groups.map((group) => ({
    title: `${group.name} (${group.count})`,
    value: group.name,
  })),
)

const segmentItems = computed(() =>
  contactsStore.segments.map((segment) => ({
    title: `${segment.name} (${segment.sendable_count.toLocaleString()})`,
    value: segment.id,
  })),
)

const defaultRegion = computed<CountryCode | undefined>(() => {
  if (!composeFrom.value) return undefined
  return parsePhoneNumberFromString(composeFrom.value)?.country
})

const recipients = computed(() => {
  const candidates = [
    ...groupPhoneNumbers.value,
    ...splitTypedNumbers(typedNumbers.value),
  ]
  const valid: string[] = []
  const invalid: string[] = []
  const seen = new Set<string>()

  for (const candidate of candidates) {
    const normalized = normalizeRecipient(candidate)
    if (!normalized) {
      if (!composeFrom.value && isLocalNumber(candidate)) continue
      if (!invalid.includes(candidate)) invalid.push(candidate)
      continue
    }
    if (seen.has(normalized)) continue
    seen.add(normalized)
    valid.push(normalized)
  }

  return { valid, invalid }
})

const selectedTemplate = computed(
  () =>
    templatesStore.templates.find(
      (template) => template.id === selectedTemplateId.value,
    ) ?? null,
)

const templateItems = computed(() =>
  templatesStore.templates.map((template) => ({
    title: template.name,
    value: template.id,
    props: {
      subtitle: [templateKindTitle(template.kind), template.brand]
        .filter(Boolean)
        .join(' · '),
    },
  })),
)

const personalized = computed(() => hasTemplateVariables(composeContent.value))
const unknownVariables = computed(() =>
  unknownTemplateVariables(composeContent.value),
)

function renderFor(number: string | undefined): string {
  return renderTemplate(
    composeContent.value,
    templateDataFor(
      number ? recipientContacts.value.get(number) : null,
      selectedTemplate.value?.brand ?? '',
      selectedTemplate.value?.language ?? 'ne',
    ),
  )
}

// The first recipient's message, as they will get it.
const previewNumber = computed(() => recipients.value.valid[0])
const previewText = computed(() => renderFor(previewNumber.value))
const previewName = computed(() => {
  const contact = previewNumber.value
    ? recipientContacts.value.get(previewNumber.value)
    : undefined
  return contact?.name || previewNumber.value || ''
})

const smsInfo = computed(() =>
  smsLength(personalized.value ? previewText.value : composeContent.value),
)

// With variables, names change the length, so count parts for everyone.
const partsRange = computed(() => {
  if (!personalized.value || recipients.value.valid.length === 0) return null
  let min = Infinity
  let max = 0
  let longer = 0
  for (const number of recipients.value.valid) {
    const parts = smsLength(renderFor(number)).parts
    min = Math.min(min, parts)
    if (parts > max) {
      max = parts
    }
    if (parts > smsInfo.value.parts) longer++
  }
  return { min, max, longer }
})

function applyTemplate(id: string | null) {
  selectedTemplateId.value = id
  const template = selectedTemplate.value
  if (!template) return
  composeContent.value = composeTemplate(template, templatesStore.signatures)
}

// Scheduling: send later at a chosen local date and time (up to 30 days ahead).
const MAX_SCHEDULE_DAYS = 30
const scheduleLater = ref(false)
const scheduleAt = ref('')

function toLocalInputValue(date: Date): string {
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

const scheduleMin = computed(() => toLocalInputValue(new Date()))
const scheduleMax = computed(() =>
  toLocalInputValue(new Date(Date.now() + MAX_SCHEDULE_DAYS * 86400000)),
)

const scheduledDate = computed<Date | null>(() => {
  if (!scheduleLater.value || !scheduleAt.value) return null
  const date = new Date(scheduleAt.value)
  return Number.isNaN(date.getTime()) ? null : date
})

const scheduleError = computed(() => {
  if (!scheduleLater.value) return ''
  if (!scheduledDate.value) return 'Pick the date and time to start sending.'
  if (scheduledDate.value.getTime() < Date.now() + 60000)
    return 'Pick a time at least a minute from now.'
  if (scheduledDate.value.getTime() > Date.now() + MAX_SCHEDULE_DAYS * 86400000)
    return `You can schedule up to ${MAX_SCHEDULE_DAYS} days ahead.`
  return ''
})

watch(scheduleLater, (enabled) => {
  if (enabled && !scheduleAt.value) {
    scheduleAt.value = toLocalInputValue(new Date(Date.now() + 3600000))
  }
})

function formatSchedule(date: Date | string): string {
  return new Date(date).toLocaleString(undefined, {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    hour: 'numeric',
    minute: '2-digit',
  })
}

const canSend = computed(
  () =>
    composeFrom.value !== '' &&
    recipients.value.valid.length > 0 &&
    composeContent.value.trim().length > 0 &&
    unknownVariables.value.length === 0 &&
    audienceReady.value &&
    sendCount.value > 0 &&
    !sendingCompose.value &&
    !resolvingGroups.value &&
    !scheduleError.value,
)

function splitTypedNumbers(value: string): string[] {
  return value
    .split(/[\s,;]+/)
    .map((item) => item.trim())
    .filter((item) => item.length > 0)
}

function normalizeRecipient(value: string): string | null {
  const trimmed = value.trim()
  if (!trimmed) return null

  const parsed = parsePhoneNumberFromString(trimmed, defaultRegion.value)
  if (!parsed?.isValid()) return null
  return parsed.number
}

function isLocalNumber(value: string): boolean {
  return !value.trim().startsWith('+')
}

function pluralize(count: number, singular: string, plural: string): string {
  return `${count} ${count === 1 ? singular : plural}`
}

watch(
  [() => phonesStore.owner, () => phonesStore.phones],
  () => {
    if (composeFrom.value) return
    composeFrom.value =
      phonesStore.owner ?? phonesStore.phones[0]?.phone_number ?? ''
  },
  { immediate: true },
)

async function resolveGroupRecipients() {
  // Groups and segments both resolve to contacts. Contacts who opted out of
  // marketing SMS are left out and counted so the sender can see why.
  const sources: Record<string, string>[] = [
    ...selectedGroups.value.map((group) => ({ group })),
    ...selectedSegments.value.map((segment) => ({ segment })),
  ]
  const generation = ++resolveGroupsGeneration

  if (sources.length === 0) {
    groupPhoneNumbers.value = []
    recipientContacts.value = new Map()
    optedOutSkipped.value = 0
    resolvingGroups.value = false
    return
  }

  resolvingGroups.value = true
  const numbers = new Set<string>()
  const contacts = new Map<string, EntitiesContact>()
  const optedOut = new Set<string>()

  try {
    const api = useApi()
    for (const source of sources) {
      let skip = 0
      for (;;) {
        const response = await api<{ data: EntitiesContact[] }>(
          '/v1/contacts',
          {
            params: {
              ...source,
              skip,
              limit: 100,
            },
          },
        )
        const page = response.data ?? []
        for (const contact of page) {
          if (contact.opted_out_at) {
            optedOut.add(contact.id)
            continue
          }
          for (const number of contact.phone_numbers ?? []) {
            numbers.add(number)
            contacts.set(number, contact)
          }
        }
        if (page.length < 100) break
        skip += page.length
      }
    }
    if (generation === resolveGroupsGeneration) {
      groupPhoneNumbers.value = [...numbers]
      recipientContacts.value = contacts
      optedOutSkipped.value = optedOut.size
    }
  } catch (error: unknown) {
    if (generation === resolveGroupsGeneration) {
      groupPhoneNumbers.value = []
      recipientContacts.value = new Map()
      optedOutSkipped.value = 0
      notificationsStore.addNotification({
        message: getApiErrorMessage(
          error,
          'Error while loading the contacts of the selected groups and segments',
        ),
        type: 'error',
      })
    }
  } finally {
    if (generation === resolveGroupsGeneration) {
      resolvingGroups.value = false
    }
  }
}

watch(
  [selectedGroups, selectedSegments],
  () => {
    void resolveGroupRecipients()
  },
  { deep: true },
)

function currentAudienceKey(): string {
  return JSON.stringify([
    recipients.value.valid,
    selectedTemplateId.value,
    ignoreCap.value,
  ])
}

const audienceReady = computed(
  () =>
    audienceCheck.value !== null &&
    !checkingAudience.value &&
    audienceCheckKey.value === currentAudienceKey(),
)

const sendCount = computed(() =>
  audienceReady.value
    ? (audienceCheck.value?.recipients.length ?? 0)
    : recipients.value.valid.length,
)

const audienceText = computed(() =>
  audienceCheck.value
    ? audienceSummary(audienceCheck.value, optedOutSkipped.value)
    : '',
)

const leftOutReasons = computed(() =>
  audienceCheck.value
    ? audienceReasons(audienceCheck.value, optedOutSkipped.value)
    : [],
)

async function runAudienceCheck() {
  const key = currentAudienceKey()
  const numbers = [...recipients.value.valid]
  const generation = ++audienceGeneration
  if (numbers.length === 0) {
    audienceCheck.value = null
    audienceCheckKey.value = key
    checkingAudience.value = false
    return
  }

  checkingAudience.value = true
  try {
    const api = useApi()
    const checks: EntitiesAudienceCheck[] = []
    for (
      let index = 0;
      index < numbers.length;
      index += AUDIENCE_CHECK_CHUNK_SIZE
    ) {
      const response = await api<{ data: EntitiesAudienceCheck }>(
        '/v1/audience/check',
        {
          method: 'POST',
          body: {
            recipients: numbers.slice(index, index + AUDIENCE_CHECK_CHUNK_SIZE),
            template_id: selectedTemplateId.value ?? undefined,
            ignore_cap: ignoreCap.value,
          },
        },
      )
      checks.push(response.data)
    }
    if (generation === audienceGeneration) {
      audienceCheck.value = mergeAudienceChecks(checks)
      audienceCheckKey.value = key
    }
  } catch (error: unknown) {
    if (generation === audienceGeneration) {
      audienceCheck.value = null
      audienceCheckKey.value = ''
      notificationsStore.addNotification({
        message: getApiErrorMessage(
          error,
          'Error while checking who can get this message',
        ),
        type: 'error',
      })
    }
  } finally {
    if (generation === audienceGeneration) checkingAudience.value = false
  }
}

watch(
  () => currentAudienceKey(),
  () => {
    if (audienceTimer) clearTimeout(audienceTimer)
    audienceTimer = setTimeout(() => void runAudienceCheck(), 400)
  },
)

onBeforeUnmount(() => {
  if (audienceTimer) clearTimeout(audienceTimer)
})

const batchPlan = computed(() =>
  bulkBatchPlan(sendCount.value, selectedPhone.value?.messages_per_minute),
)

const batchSummary = computed(() => {
  const plan = batchPlan.value
  if (plan.batches === 0) return ''
  const gap =
    plan.intervalSeconds === 60
      ? 'every minute'
      : `every ${plan.intervalSeconds} s`
  return `${pluralize(plan.batches, 'batch', 'batches')} of up to ${BULK_BATCH_SIZE}, one ${gap} · about ${formatDuration(plan.durationMinutes)}`
})

function openConfirmSend() {
  if (!canSend.value) return
  confirmSendDialog.value = true
}

async function sendCompose() {
  if (!audienceReady.value || !audienceCheck.value) return
  const recipientsToSend = [...audienceCheck.value.recipients]
  if (
    !composeFrom.value ||
    recipientsToSend.length === 0 ||
    composeContent.value.trim() === ''
  ) {
    return
  }

  const api = useApi()
  const requestId = `bulk-compose-${Date.now()}`
  const chunks: string[][] = []
  for (
    let index = 0;
    index < recipientsToSend.length;
    index += BULK_SEND_CHUNK_SIZE
  ) {
    chunks.push(recipientsToSend.slice(index, index + BULK_SEND_CHUNK_SIZE))
  }

  sendingCompose.value = true
  sendProgress.value = 0
  lastRequestId.value = ''

  let sent = 0
  try {
    for (let index = 0; index < chunks.length; index++) {
      const response = await api<{ data?: (unknown | null)[] }>(
        '/v1/messages/bulk-send',
        {
          method: 'POST',
          body: {
            from: composeFrom.value,
            to: chunks[index],
            content: composeContent.value,
            request_id: requestId,
            send_at: scheduledDate.value?.toISOString(),
            personalize: personalized.value || undefined,
            guardrails: true,
            ignore_cap: ignoreCap.value || undefined,
            template_id: selectedTemplateId.value ?? undefined,
          },
        },
      )
      // The API answers 200 even when some messages could not be saved, so count what was stored.
      sent += (response.data ?? []).filter(Boolean).length
      sendProgress.value = Math.round(((index + 1) / chunks.length) * 100)
    }

    lastRequestId.value = requestId
    confirmSendDialog.value = false
    const missed = recipientsToSend.length - sent
    notificationsStore.addNotification({
      message:
        missed > 0
          ? `${sent} of ${recipientsToSend.length} messages added to the queue. ${missed} could not be saved; check the campaign before sending again.`
          : scheduledDate.value
            ? `${sent} messages scheduled to start ${formatSchedule(scheduledDate.value)}`
            : `${sent} messages added to the queue`,
      type: missed > 0 ? 'error' : 'success',
    })
    scheduleLater.value = false
    scheduleAt.value = ''
    void fetchCampaigns(true)
  } catch (error: unknown) {
    notificationsStore.addNotification({
      message: getApiErrorMessage(
        error,
        `Error while sending bulk messages. ${sent} of ${recipientsToSend.length} were queued.`,
      ),
      type: 'error',
    })
  } finally {
    sendingCompose.value = false
  }
}

function parseErrors(error: unknown): ErrorMessages {
  const bag = new ErrorMessages()
  const data = toApiError(error).data?.data
  if (data && typeof data === 'object') {
    Object.entries(data).forEach(([key, values]) => bag.addMany(key, values))
  }
  return bag
}

async function fetchCampaigns(reset = true) {
  if (reset) {
    loadingHistory.value = true
    campaignSkip = 0
  } else {
    loadingMoreCampaigns.value = true
  }

  try {
    const api = useApi()
    const response = await api<{ data: EntitiesBulkMessage[] }>(
      '/v1/bulk-messages',
      {
        method: 'GET',
        params: {
          skip: reset ? 0 : campaignSkip,
          limit: CAMPAIGN_PAGE_SIZE,
        },
      },
    )
    const page = response.data ?? []
    campaigns.value = reset ? page : [...campaigns.value, ...page]
    campaignSkip = (reset ? 0 : campaignSkip) + page.length
    hasMoreCampaigns.value = page.length === CAMPAIGN_PAGE_SIZE
  } catch {
    notificationsStore.addNotification({
      message: 'Error while fetching campaigns',
      type: 'error',
    })
  } finally {
    loadingHistory.value = false
    loadingMoreCampaigns.value = false
  }
}

async function loadMoreCampaigns() {
  if (
    loadingMoreCampaigns.value ||
    loadingHistory.value ||
    !hasMoreCampaigns.value
  )
    return
  await fetchCampaigns(false)
}

// Campaigns with batches that have not gone out yet can be cancelled.
const cancelDialog = ref(false)
const cancelCampaign = ref<EntitiesBulkMessage | null>(null)
const cancelling = ref(false)

function hasUnsentBatches(campaign: EntitiesBulkMessage): boolean {
  return Boolean(campaign.next_batch_at)
}

function isScheduledForLater(campaign: EntitiesBulkMessage): boolean {
  return (
    Boolean(campaign.next_batch_at) &&
    campaign.delivered_count +
      campaign.sent_count +
      campaign.scheduled_count ===
      0 &&
    new Date(campaign.next_batch_at as string).getTime() > Date.now() + 60000
  )
}

function openCancelCampaign(campaign: EntitiesBulkMessage) {
  cancelCampaign.value = campaign
  cancelDialog.value = true
}

async function confirmCancelCampaign() {
  if (!cancelCampaign.value || cancelling.value) return
  cancelling.value = true
  try {
    const api = useApi()
    const response = await api<{ message: string }>(
      `/v1/bulk-messages/${encodeURIComponent(cancelCampaign.value.request_id)}/cancel`,
      { method: 'POST' },
    )
    notificationsStore.addNotification({
      message: response.message,
      type: 'success',
    })
    cancelDialog.value = false
    cancelCampaign.value = null
    await fetchCampaigns(true)
  } catch (error: unknown) {
    notificationsStore.addNotification({
      message: getApiErrorMessage(error, 'Error while cancelling the campaign'),
      type: 'error',
    })
  } finally {
    cancelling.value = false
  }
}

function openResendCampaign(campaign: EntitiesBulkMessage) {
  resendCampaign.value = campaign
  resendDialog.value = true
}

async function confirmResendCampaign() {
  if (!resendCampaign.value || resending.value) return

  resending.value = true
  try {
    const api = useApi()
    const response = await api<{
      data: { requeued: number }
      message: string
    }>(
      `/v1/bulk-messages/${encodeURIComponent(resendCampaign.value.request_id)}/resend`,
      {
        method: 'POST',
        body: { statuses: ['failed', 'expired'] },
      },
    )
    notificationsStore.addNotification({
      message: response.message,
      type: 'success',
    })
    resendDialog.value = false
    resendCampaign.value = null
    await fetchCampaigns(true)
  } catch (error: unknown) {
    notificationsStore.addNotification({
      message: getApiErrorMessage(error, 'Error while resending messages'),
      type: 'error',
    })
  } finally {
    resending.value = false
  }
}

async function sendBulkMessages() {
  loading.value = true
  errorMessages.value = new ErrorMessages()
  errorTitle.value = ''

  try {
    const api = useApi()
    const formData = new FormData()
    if (formFile.value) formData.append('document', formFile.value)
    const response = await api<{ message?: string }>('/v1/bulk-messages', {
      method: 'POST',
      body: formData,
    })
    notificationsStore.addNotification({
      message: response?.message ?? 'Bulk messages sent successfully',
      type: 'success',
    })
    loading.value = false
    formFile.value = null
    await fetchCampaigns(true)
  } catch (error: unknown) {
    errorTitle.value = capitalize(
      toApiError(error).data?.message ?? 'Error while sending bulk messages',
    )
    errorMessages.value = parseErrors(error)
    notificationsStore.addNotification({
      message:
        toApiError(error).data?.message ?? 'Errors while sending bulk messages',
      type: 'error',
    })
    loading.value = false
  }
}

onMounted(async () => {
  await authStore.loadUser()
  await Promise.allSettled([
    phonesStore.loadPhones(),
    contactsStore.loadGroups(),
    contactsStore.loadSegments(),
    templatesStore.loadTemplates(),
  ])
  const requested = route.query.template
  if (typeof requested === 'string') applyTemplate(requested)
  loading.value = false
  await fetchCampaigns(true)
})
</script>

<template>
  <VContainer fluid class="px-0 pt-0" :class="{ 'fill-height': true }">
    <div class="w-100 h-100">
      <VAppBar>
        <VBtn icon to="/threads">
          <VIcon :icon="mdiArrowLeft" />
        </VBtn>
        <VToolbarTitle>
          <div class="py-16">Bulk Messages</div>
        </VToolbarTitle>
        <VProgressLinear
          :active="loading"
          color="primary"
          :indeterminate="loading"
          location="bottom"
          absolute
        />
      </VAppBar>
      <VContainer>
        <VRow>
          <VCol cols="12" md="10" offset-md="1" xxl="8" offset-xxl="2">
            <h5 class="text-headline-large mb-3 mt-3">Bulk Messages</h5>
            <p class="text-medium-emphasis">
              Compose a message for segments, contact groups or typed numbers,
              or upload our bulk SMS
              <a
                class="text-decoration-none hover:text-decoration-underline"
                download
                href="/templates/httpsms-bulk.csv"
                >CSV template</a
              >
              or
              <a
                class="text-decoration-none hover:text-decoration-underline"
                download
                href="/templates/httpsms-bulk.xlsx"
                >Excel template</a
              >. You can also configure
              <NuxtLink
                class="text-decoration-none hover:text-decoration-underline"
                to="/settings/#send-schedules"
                >send schedules</NuxtLink
              >
              on your phone to make sure messages are sent out at specific times
              of the day e.g
              <span class="text-medium-emphasis">Mon - Fri 9am - 5pm.</span>
            </p>

            <VTabs v-model="tab" color="primary" class="mb-6">
              <VTab value="compose" :prepend-icon="mdiTextBoxOutline">
                Compose
              </VTab>
              <VTab value="upload" :prepend-icon="mdiMicrosoftExcel">
                Upload file
              </VTab>
            </VTabs>

            <VWindow v-model="tab">
              <VWindowItem value="compose">
                <VCard class="sg-card pa-2 pa-sm-4" variant="flat">
                  <VCardText>
                    <VRow density="comfortable">
                      <VCol cols="12" md="4">
                        <VSelect
                          v-model="composeFrom"
                          :items="phoneItems"
                          label="From phone"
                          color="primary"
                          variant="outlined"
                          density="comfortable"
                          hide-details
                        />
                      </VCol>
                      <VCol cols="12" md="4">
                        <VSelect
                          v-model="selectedSegments"
                          :items="segmentItems"
                          label="Segments"
                          color="primary"
                          variant="outlined"
                          density="comfortable"
                          multiple
                          chips
                          closable-chips
                          hide-details
                          no-data-text="No segments yet. Save one from the Contacts page."
                        />
                      </VCol>
                      <VCol cols="12" md="4">
                        <VSelect
                          v-model="selectedGroups"
                          :items="groupItems"
                          label="Contact groups"
                          color="primary"
                          variant="outlined"
                          density="comfortable"
                          multiple
                          chips
                          closable-chips
                          hide-details
                          no-data-text="No contact groups yet. Add groups to your contacts first."
                        />
                      </VCol>
                    </VRow>

                    <VTextarea
                      v-model="typedNumbers"
                      label="Or type numbers"
                      placeholder="Commas, spaces or new lines: +18005550199, +18005550100"
                      color="primary"
                      variant="outlined"
                      density="comfortable"
                      rows="2"
                      auto-grow
                      max-rows="6"
                      hide-details
                      class="mt-4"
                    />
                    <p
                      v-if="!composeFrom"
                      class="text-caption text-medium-emphasis mt-1 mb-0"
                    >
                      Pick a From phone to validate local numbers
                    </p>

                    <div class="d-flex flex-wrap align-center ga-2 mt-4">
                      <VChip
                        :color="
                          recipients.invalid.length ? 'warning' : 'primary'
                        "
                        variant="tonal"
                        :prepend-icon="
                          recipients.invalid.length
                            ? mdiAlertCircleOutline
                            : mdiAccountGroupOutline
                        "
                      >
                        {{
                          pluralize(
                            recipients.valid.length,
                            'recipient',
                            'recipients',
                          )
                        }}<span v-if="recipients.invalid.length">
                          ·
                          {{
                            pluralize(
                              recipients.invalid.length,
                              'invalid number',
                              'invalid numbers',
                            )
                          }}
                          skipped</span
                        ><span v-if="optedOutSkipped">
                          ·
                          {{ optedOutSkipped.toLocaleString() }} opted out left
                          out</span
                        >
                      </VChip>
                      <VProgressCircular
                        v-if="resolvingGroups"
                        indeterminate
                        color="primary"
                        size="20"
                      />
                      <span
                        v-if="resolvingGroups"
                        class="text-caption text-medium-emphasis"
                      >
                        Loading recipients…
                      </span>
                    </div>

                    <VSheet
                      v-if="recipients.valid.length"
                      rounded="lg"
                      class="sg-audience pa-3 mt-3"
                    >
                      <div class="d-flex align-center ga-2">
                        <VIcon
                          :icon="mdiShieldCheckOutline"
                          size="small"
                          color="primary"
                        />
                        <span v-if="audienceCheck" class="text-body-2">
                          {{ audienceText }}
                        </span>
                        <span v-else class="text-body-2 text-medium-emphasis">
                          Checking who can get this message…
                        </span>
                        <VSpacer />
                        <VProgressCircular
                          v-if="checkingAudience"
                          indeterminate
                          size="18"
                          width="2"
                          color="primary"
                        />
                      </div>
                      <div
                        v-if="leftOutReasons.length"
                        class="d-flex flex-wrap ga-2 mt-2"
                      >
                        <VChip
                          v-for="reason in leftOutReasons"
                          :key="reason.key"
                          size="small"
                          variant="tonal"
                        >
                          {{ reason.count.toLocaleString() }}
                          {{ reason.label }}
                        </VChip>
                      </div>
                      <p
                        v-if="audienceCheck?.stage_rule"
                        class="text-caption text-medium-emphasis mt-2 mb-0"
                      >
                        {{ audienceCheck.stage_rule }}
                      </p>
                      <VSwitch
                        v-model="ignoreCap"
                        color="warning"
                        density="compact"
                        hide-details
                        inset
                        class="mt-1"
                        label="Also send to people messaged in the last 7 days"
                      />
                    </VSheet>

                    <div
                      v-if="batchSummary"
                      class="d-flex align-center ga-1 mt-2 text-caption text-medium-emphasis"
                    >
                      <VIcon :icon="mdiClockOutline" size="16" />
                      <span>{{ batchSummary }}</span>
                    </div>

                    <VExpansionPanels
                      v-if="recipients.invalid.length"
                      variant="accordion"
                      class="mt-3"
                    >
                      <VExpansionPanel
                        :title="`${pluralize(recipients.invalid.length, 'invalid number', 'invalid numbers')} skipped`"
                      >
                        <VExpansionPanelText>
                          <div class="d-flex flex-wrap ga-2">
                            <VChip
                              v-for="number in recipients.invalid"
                              :key="number"
                              size="small"
                              variant="outlined"
                              color="warning"
                            >
                              {{ number }}
                            </VChip>
                          </div>
                        </VExpansionPanelText>
                      </VExpansionPanel>
                    </VExpansionPanels>

                    <div class="d-flex flex-wrap align-center ga-2 mt-4">
                      <VAutocomplete
                        :model-value="selectedTemplateId"
                        :items="templateItems"
                        label="Template"
                        placeholder="Write a new message"
                        persistent-placeholder
                        color="primary"
                        variant="outlined"
                        density="comfortable"
                        :prepend-inner-icon="mdiTextBoxMultipleOutline"
                        clearable
                        hide-details
                        class="flex-grow-1"
                        @update:model-value="applyTemplate"
                      />
                      <VBtn
                        variant="text"
                        color="primary"
                        to="/message-templates"
                      >
                        Manage templates
                      </VBtn>
                    </div>

                    <VTextarea
                      v-model="composeContent"
                      label="Message"
                      color="primary"
                      variant="outlined"
                      density="comfortable"
                      rows="4"
                      auto-grow
                      max-rows="10"
                      hide-details
                      class="mt-4"
                    />
                    <div
                      class="d-flex flex-wrap justify-space-between ga-2 mt-1 text-caption text-medium-emphasis"
                    >
                      <span
                        >{{ smsInfo.length }} characters<template
                          v-if="personalized && previewNumber"
                        >
                          for the first recipient</template
                        ></span
                      >
                      <span>
                        <template
                          v-if="partsRange && partsRange.min !== partsRange.max"
                        >
                          {{ partsRange.min }}–{{ partsRange.max }} SMS parts
                          ({{ partsRange.longer.toLocaleString() }} longer than
                          the preview)
                        </template>
                        <template v-else>
                          {{ smsInfo.parts }} SMS
                          {{ smsInfo.parts === 1 ? 'part' : 'parts' }}
                        </template>
                        ·
                        {{
                          smsInfo.encoding === 'UCS-2'
                            ? 'Nepali/Unicode, 70 per part'
                            : 'Plain text, 160 per part'
                        }}
                      </span>
                    </div>
                    <VAlert
                      v-if="unknownVariables.length"
                      type="warning"
                      variant="tonal"
                      density="compact"
                      class="mt-3"
                    >
                      Unknown variable {{ '{'
                      }}{{ unknownVariables.join('}, {') }}{{ '}' }}. Use name,
                      first_name, business, brand, interest, city or area.
                    </VAlert>
                    <VSheet
                      v-if="personalized && previewNumber"
                      rounded="lg"
                      class="sg-compose-preview pa-3 mt-3"
                    >
                      <div class="text-caption text-medium-emphasis mb-1">
                        Preview for {{ previewName }} · each recipient gets
                        their own name and details
                      </div>
                      <div class="sg-compose-bubble text-body-2">
                        {{ previewText }}
                      </div>
                    </VSheet>

                    <div class="d-flex flex-wrap align-center ga-4 mt-4">
                      <VSwitch
                        v-model="scheduleLater"
                        color="primary"
                        label="Send later"
                        density="compact"
                        inset
                        hide-details
                      />
                      <VTextField
                        v-if="scheduleLater"
                        v-model="scheduleAt"
                        type="datetime-local"
                        label="Start sending at"
                        variant="outlined"
                        density="compact"
                        color="primary"
                        :min="scheduleMin"
                        :max="scheduleMax"
                        :prepend-inner-icon="mdiCalendarClock"
                        :error-messages="scheduleError ? [scheduleError] : []"
                        style="max-width: 280px"
                      />
                    </div>

                    <div class="d-flex flex-wrap align-center ga-2 mt-5">
                      <VBtn
                        color="primary"
                        size="large"
                        :prepend-icon="
                          scheduleLater ? mdiCalendarClock : mdiSendCheck
                        "
                        :disabled="!canSend"
                        @click="openConfirmSend"
                      >
                        {{
                          scheduleLater ? 'Schedule Messages' : 'Send Messages'
                        }}
                      </VBtn>
                      <VProgressLinear
                        v-if="sendingCompose"
                        :model-value="sendProgress"
                        color="primary"
                        height="8"
                        rounded
                        class="flex-grow-1"
                        style="min-width: 160px"
                      />
                      <VBtn
                        v-if="lastRequestId"
                        variant="text"
                        color="primary"
                        :append-icon="mdiOpenInNew"
                        :to="`/bulk-messages/${encodeURIComponent(lastRequestId)}`"
                      >
                        View campaign
                      </VBtn>
                      <VSpacer />
                      <VBtn
                        v-if="mdAndUp"
                        variant="plain"
                        color="info"
                        href="mailto:arnold@httpsms.com?subject=I'm having trouble with the bulk messages"
                      >
                        I Need Help
                      </VBtn>
                    </div>
                  </VCardText>
                </VCard>
              </VWindowItem>

              <VWindowItem value="upload">
                <VCard class="sg-card pa-2 pa-sm-4" variant="flat">
                  <VCardText>
                    <VAlert
                      v-if="errorTitle"
                      variant="tonal"
                      type="warning"
                      prominent
                    >
                      <h6 class="text-title-large font-weight-bold">
                        {{ errorTitle }}
                      </h6>
                      <ul class="text-body-medium">
                        <li
                          v-for="message in errorMessages.get('document')"
                          :key="message"
                        >
                          {{ message }}
                        </li>
                      </ul>
                    </VAlert>
                    <form>
                      <VFileInput
                        v-model="formFile"
                        label="File"
                        color="primary"
                        accept=".csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
                        :error-messages="errorMessages.get('document')"
                        :append-inner-icon="mdiMicrosoftExcel"
                        variant="outlined"
                      />
                      <div class="d-flex">
                        <loading-button
                          color="primary"
                          type="submit"
                          size="large"
                          :loading="loading"
                          :disabled="loading"
                          :icon="mdiSendCheck"
                          @click="sendBulkMessages"
                        >
                          Send Bulk Messages
                        </loading-button>
                        <VSpacer />
                        <VBtn
                          v-if="mdAndUp"
                          variant="plain"
                          color="info"
                          href="mailto:arnold@httpsms.com?subject=I'm having trouble with the bulk messages"
                        >
                          I Need Help
                        </VBtn>
                      </div>
                    </form>
                  </VCardText>
                </VCard>
              </VWindowItem>
            </VWindow>
          </VCol>
        </VRow>
        <VRow class="mt-8">
          <VCol cols="12" md="10" offset-md="1" xxl="8" offset-xxl="2">
            <div class="d-flex flex-wrap align-end justify-space-between mb-3">
              <div>
                <h4 class="text-headline-large mb-1">Campaigns</h4>
                <p class="text-medium-emphasis mb-0">
                  Every bulk send is tracked as a campaign. Open one to see its
                  delivery breakdown and resend anything that failed.
                </p>
              </div>
              <VBtn
                variant="text"
                color="primary"
                :prepend-icon="mdiRefresh"
                :loading="loadingHistory"
                :disabled="loadingHistory"
                @click="fetchCampaigns(true)"
              >
                Refresh
              </VBtn>
            </div>

            <VProgressLinear
              v-if="loadingHistory && campaigns.length === 0"
              color="primary"
              indeterminate
              class="mb-4"
            />

            <div
              v-else-if="campaigns.length === 0"
              class="sg-empty text-center py-12"
            >
              <div class="sg-empty__badge">
                <img
                  src="/img/saubhagya-mark.png"
                  alt=""
                  width="72"
                  height="72"
                />
              </div>
              <h3 class="text-headline-medium mt-6 mb-2">No campaigns yet</h3>
              <p class="text-medium-emphasis mt-0 mb-0">
                Send a bulk message above and it will show up here.
              </p>
            </div>

            <div v-else class="d-flex flex-column" style="gap: 16px">
              <VCard
                v-for="campaign in campaigns"
                :key="campaign.request_id"
                class="sg-card campaign-card"
                rounded="xl"
                variant="flat"
              >
                <VCardText>
                  <div
                    class="d-flex flex-wrap align-start justify-space-between"
                    style="gap: 16px"
                  >
                    <div class="flex-grow-1" style="min-width: 220px">
                      <div class="text-title-large font-weight-bold">
                        {{ cleanCampaignName(campaign.request_id) }}
                      </div>
                      <div class="text-body-medium text-medium-emphasis">
                        Created {{ formatTimestamp(campaign.created_at) }} ·
                        {{ campaign.total }} messages
                      </div>
                      <div
                        v-if="hasUnsentBatches(campaign)"
                        class="d-flex align-center ga-1 mt-1 text-body-medium"
                      >
                        <VIcon
                          :icon="mdiCalendarClock"
                          size="16"
                          color="primary"
                        />
                        <span v-if="isScheduledForLater(campaign)">
                          Scheduled to start
                          <strong>{{
                            formatSchedule(campaign.next_batch_at as string)
                          }}</strong>
                        </span>
                        <span v-else>
                          Sending in batches · last batch due
                          {{ formatSchedule(campaign.last_batch_at as string) }}
                        </span>
                      </div>
                      <div
                        v-if="campaign.cancelled_count"
                        class="text-body-medium text-medium-emphasis mt-1"
                      >
                        {{ campaign.cancelled_count }} cancelled
                      </div>
                    </div>
                    <div class="d-flex flex-wrap ga-2">
                      <VBtn
                        color="primary"
                        variant="tonal"
                        rounded="pill"
                        :to="`/bulk-messages/${encodeURIComponent(campaign.request_id)}`"
                      >
                        View
                      </VBtn>
                      <VBtn
                        v-if="campaignFailedCount(campaign) > 0"
                        color="error"
                        variant="tonal"
                        rounded="pill"
                        :prepend-icon="mdiRefresh"
                        @click="openResendCampaign(campaign)"
                      >
                        Resend failed ({{ campaignFailedCount(campaign) }})
                      </VBtn>
                      <VBtn
                        v-if="hasUnsentBatches(campaign)"
                        color="warning"
                        variant="tonal"
                        rounded="pill"
                        :prepend-icon="mdiCancel"
                        @click="openCancelCampaign(campaign)"
                      >
                        Cancel unsent
                      </VBtn>
                    </div>
                  </div>

                  <CampaignProgress class="mt-4" :campaign="campaign" />
                </VCardText>
              </VCard>
            </div>

            <div v-if="hasMoreCampaigns" class="text-center mt-6">
              <VBtn
                color="primary"
                variant="tonal"
                rounded="pill"
                :loading="loadingMoreCampaigns"
                :disabled="loadingMoreCampaigns"
                @click="loadMoreCampaigns"
              >
                Load more
              </VBtn>
            </div>
          </VCol>
        </VRow>
      </VContainer>
    </div>

    <VDialog v-model="confirmSendDialog" max-width="480" opacity="0.9">
      <VCard>
        <VCardTitle>{{
          scheduledDate ? 'Schedule bulk messages?' : 'Send bulk messages?'
        }}</VCardTitle>
        <VCardText class="text-medium-emphasis">
          Send to
          <strong>{{ sendCount.toLocaleString() }} recipients</strong>
          from
          <strong>{{ fromLabel }}</strong><template v-if="scheduledDate">
            starting
            <strong>{{ formatSchedule(scheduledDate) }}</strong></template
          >? They go out in
          {{ pluralize(batchPlan.batches, 'batch', 'batches') }} of up to
          {{ BULK_BATCH_SIZE }}, taking about
          <strong>{{ formatDuration(batchPlan.durationMinutes) }}</strong>.
          Batches keep going even if the server restarts.
          <template v-if="personalized">
            Each message is filled in with the recipient's own details.
          </template>
        </VCardText>
        <VCardActions class="pb-4">
          <VBtn
            color="primary"
            variant="flat"
            :prepend-icon="mdiSendCheck"
            :loading="sendingCompose"
            :disabled="sendingCompose"
            @click="sendCompose"
          >
            {{ scheduledDate ? 'Schedule Messages' : 'Send Messages' }}
          </VBtn>
          <VSpacer />
          <VBtn
            color="warning"
            variant="text"
            :disabled="sendingCompose"
            @click="confirmSendDialog = false"
          >
            Cancel
          </VBtn>
        </VCardActions>
      </VCard>
    </VDialog>

    <VDialog v-model="cancelDialog" max-width="480" opacity="0.9">
      <VCard>
        <VCardTitle>Cancel unsent messages?</VCardTitle>
        <VCardText class="text-medium-emphasis">
          Cancel the messages of
          <strong v-if="cancelCampaign">{{
            cleanCampaignName(cancelCampaign.request_id)
          }}</strong>
          that have not gone out yet? Messages already sent to the phone are not
          affected. This cannot be undone.
        </VCardText>
        <VCardActions class="pb-4">
          <VBtn
            color="warning"
            variant="flat"
            :prepend-icon="mdiCancel"
            :loading="cancelling"
            :disabled="cancelling"
            @click="confirmCancelCampaign"
          >
            Cancel unsent
          </VBtn>
          <VSpacer />
          <VBtn
            variant="text"
            :disabled="cancelling"
            @click="cancelDialog = false"
          >
            Keep sending
          </VBtn>
        </VCardActions>
      </VCard>
    </VDialog>

    <VDialog v-model="resendDialog" max-width="480" opacity="0.9">
      <VCard>
        <VCardTitle>Resend failed messages?</VCardTitle>
        <VCardText class="text-medium-emphasis">
          Queue
          <strong>{{ resendOpenCount }} failed or expired messages</strong>
          from
          <strong v-if="resendCampaign">{{
            cleanCampaignName(resendCampaign.request_id)
          }}</strong>
          again? They go back through your phone's send rate limit and schedule.
        </VCardText>
        <VCardActions class="pb-4">
          <VBtn
            color="error"
            variant="flat"
            :prepend-icon="mdiRefresh"
            :loading="resending"
            :disabled="resending"
            @click="confirmResendCampaign"
          >
            Resend messages
          </VBtn>
          <VSpacer />
          <VBtn
            color="warning"
            variant="text"
            :disabled="resending"
            @click="resendDialog = false"
          >
            Cancel
          </VBtn>
        </VCardActions>
      </VCard>
    </VDialog>
  </VContainer>
</template>

<style scoped>
.sg-audience {
  background: color-mix(in srgb, var(--sg-ink) 5%, transparent);
}

.sg-compose-preview {
  background: color-mix(in srgb, var(--sg-ink) 5%, transparent);
}

.sg-compose-bubble {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  border-radius: 16px 16px 16px 4px;
  padding: 10px 14px;
  background: color-mix(in srgb, var(--sg-ink) 8%, transparent);
}

.campaign-card {
  transition: box-shadow 0.15s ease;
}

.campaign-card:hover {
  box-shadow: var(--sg-shadow);
}
</style>
