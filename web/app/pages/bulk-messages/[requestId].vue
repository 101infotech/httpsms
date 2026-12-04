<script setup lang="ts">
import {
  mdiAlert,
  mdiArrowLeft,
  mdiCheck,
  mdiCheckAll,
  mdiProgressCheck,
  mdiRefresh,
} from '@mdi/js'
import type {
  EntitiesBulkMessage,
  EntitiesContact,
  EntitiesMessage,
} from '~~/shared/types/api'
import {
  campaignFailedCount,
  cleanCampaignName,
  failureReasonLabel,
} from '~/utils/campaign'
import { getApiErrorMessage } from '~/utils/api-error'

definePageMeta({
  middleware: ['auth'],
})

useHead({
  title: 'Campaign - Saubhagya SMS',
})

const MESSAGE_PAGE_SIZE = 100
const REFRESH_INTERVAL_MS = 15000

const statusFilters = [
  { title: 'All', value: '' },
  { title: 'Pending', value: 'pending' },
  { title: 'Scheduled', value: 'scheduled' },
  { title: 'Sending', value: 'sending' },
  { title: 'Sent', value: 'sent' },
  { title: 'Delivered', value: 'delivered' },
  { title: 'Failed', value: 'failed' },
  { title: 'Expired', value: 'expired' },
]

const route = useRoute()
const authStore = useAuthStore()
const notificationsStore = useNotificationsStore()
const phonesStore = usePhonesStore()
const { formatPhoneNumber, formatTimestamp, capitalize } = useFilters()
const { useApi } = useApiComposable()

const requestId = computed(() => String(route.params.requestId ?? ''))
const campaign = ref<EntitiesBulkMessage | null>(null)
const messages = ref<EntitiesMessage[]>([])
const contactNames = ref<Record<string, string>>({})
const loading = ref(true)
const refreshing = ref(false)
const loadingMore = ref(false)
const errorMessage = ref('')
const statusFilter = ref('')
const resendDialog = ref(false)
const resending = ref(false)
const hasMore = ref(false)

let skip = 0
let refreshTimer: ReturnType<typeof setInterval> | null = null

const failedCount = computed(() =>
  campaign.value ? campaignFailedCount(campaign.value) : 0,
)

const hasActiveMessages = computed(() => {
  if (!campaign.value) return false
  if (campaign.value.pending_count + campaign.value.scheduled_count > 0)
    return true
  return messages.value.some((message) =>
    ['pending', 'scheduled', 'sending'].includes(message.status),
  )
})

function apiBasePath(): string {
  return `/v1/bulk-messages/${encodeURIComponent(requestId.value)}`
}

function contactName(message: EntitiesMessage): string {
  return contactNames.value[message.contact] ?? ''
}

function recipientLabel(message: EntitiesMessage): string {
  return contactName(message) || formatPhoneNumber(message.contact)
}

function phoneLabel(message: EntitiesMessage): string {
  const phone = phonesStore.phones.find(
    (item) => item.phone_number === message.owner,
  )
  return phone
    ? phonesStore.phoneLabel(phone)
    : formatPhoneNumber(message.owner)
}

function simLabel(message: EntitiesMessage): string {
  return message.sim === 'DEFAULT' ? 'default SIM' : message.sim
}

function statusColor(status: string): string {
  if (status === 'delivered') return 'success'
  if (status === 'sent') return 'primary'
  if (status === 'failed') return 'error'
  if (status === 'expired') return 'warning'
  return 'cyan'
}

function statusIcon(status: string): string {
  if (status === 'delivered') return mdiCheckAll
  if (status === 'sent') return mdiCheck
  if (status === 'failed' || status === 'expired') return mdiAlert
  return mdiProgressCheck
}

async function fetchCampaign(): Promise<EntitiesBulkMessage> {
  const api = useApi()
  const response = await api<{ data: EntitiesBulkMessage }>(apiBasePath(), {
    method: 'GET',
  })
  return response.data
}

async function fetchMessages(offset: number): Promise<EntitiesMessage[]> {
  const api = useApi()
  const params: Record<string, string | number> = {
    skip: offset,
    limit: MESSAGE_PAGE_SIZE,
  }
  if (statusFilter.value) params.status = statusFilter.value

  const response = await api<{ data: EntitiesMessage[] }>(
    `${apiBasePath()}/messages`,
    { method: 'GET', params },
  )
  return response.data ?? []
}

async function refreshAll(showSpinner = true) {
  if (showSpinner) {
    loading.value = true
  } else {
    refreshing.value = true
  }

  try {
    const [campaignResponse, messagePage] = await Promise.all([
      fetchCampaign(),
      fetchMessages(0),
    ])
    campaign.value = campaignResponse
    messages.value = messagePage
    skip = messagePage.length
    hasMore.value = messagePage.length === MESSAGE_PAGE_SIZE
    errorMessage.value = ''
  } catch (error: unknown) {
    errorMessage.value = getApiErrorMessage(
      error,
      'Could not load this campaign',
    )
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

async function loadMore() {
  if (loading.value || loadingMore.value || !hasMore.value) return

  loadingMore.value = true
  try {
    const page = await fetchMessages(skip)
    messages.value = [...messages.value, ...page]
    skip += page.length
    hasMore.value = page.length === MESSAGE_PAGE_SIZE
    errorMessage.value = ''
  } catch (error: unknown) {
    errorMessage.value = getApiErrorMessage(
      error,
      'Could not load more messages',
    )
  } finally {
    loadingMore.value = false
  }
}

function openResendDialog() {
  if (failedCount.value === 0) return
  resendDialog.value = true
}

async function confirmResend() {
  if (resending.value) return

  resending.value = true
  try {
    const api = useApi()
    const response = await api<{ message: string }>(`${apiBasePath()}/resend`, {
      method: 'POST',
      body: { statuses: ['failed', 'expired'] },
    })
    notificationsStore.addNotification({
      message: response.message,
      type: 'success',
    })
    resendDialog.value = false
    await refreshAll(false)
  } catch (error: unknown) {
    notificationsStore.addNotification({
      message: getApiErrorMessage(error, 'Error while resending messages'),
      type: 'error',
    })
  } finally {
    resending.value = false
  }
}

async function loadContactNames() {
  const names: Record<string, string> = {}
  const api = useApi()

  try {
    for (let page = 0; page < 10; page++) {
      const response = await api<{ data: EntitiesContact[] }>('/v1/contacts', {
        params: {
          skip: page * 100,
          limit: 100,
          sort_by: 'name',
          sort_descending: false,
        },
      })
      for (const contact of response.data ?? []) {
        if (!contact.name?.trim()) continue
        for (const number of contact.phone_numbers) {
          names[number] = contact.name.trim()
        }
      }
      if ((response.data?.length ?? 0) < 100) break
    }
  } catch (error: unknown) {
    // Contact names are a nicety; the page still works with phone numbers.
    console.error(error)
  }

  contactNames.value = names
}

watch(statusFilter, () => {
  void refreshAll(true)
})

onMounted(async () => {
  try {
    await authStore.loadUser()
    await Promise.allSettled([phonesStore.loadPhones(), loadContactNames()])
    await refreshAll(true)
  } finally {
    loading.value = false
  }

  refreshTimer = setInterval(() => {
    if (hasActiveMessages.value && !loading.value && !refreshing.value) {
      void refreshAll(false)
    }
  }, REFRESH_INTERVAL_MS)
})

onBeforeUnmount(() => {
  if (refreshTimer) clearInterval(refreshTimer)
})
</script>

<template>
  <VContainer fluid class="px-0 pt-0">
    <div class="w-100">
      <VAppBar>
        <VBtn icon to="/bulk-messages">
          <VIcon :icon="mdiArrowLeft" />
        </VBtn>
        <VToolbarTitle>Campaign</VToolbarTitle>
        <VProgressLinear
          :active="loading || refreshing"
          color="primary"
          :indeterminate="loading || refreshing"
          location="bottom"
          absolute
        />
      </VAppBar>

      <VContainer class="pt-6">
        <div v-if="loading && !campaign" class="py-16 text-center">
          <VProgressCircular indeterminate color="primary" size="40" />
        </div>

        <div
          v-else-if="errorMessage && !campaign"
          class="sg-empty text-center py-16"
        >
          <div class="sg-empty__badge">
            <img src="/img/saubhagya-mark.png" alt="" width="72" height="72" />
          </div>
          <h3 class="text-headline-medium mt-6 mb-2">
            Could not load this campaign
          </h3>
          <p class="text-medium-emphasis mt-0 mb-6">{{ errorMessage }}</p>
          <VBtn color="primary" size="large" rounded="pill" @click="refreshAll">
            Try again
          </VBtn>
        </div>

        <template v-else-if="campaign">
          <div class="d-flex flex-wrap align-start justify-space-between mb-6">
            <div class="flex-grow-1" style="min-width: 240px">
              <h1 class="sg-page-title">
                {{ cleanCampaignName(campaign.request_id) }}
              </h1>
              <p class="text-body-large text-medium-emphasis mt-2 mb-0">
                Created {{ formatTimestamp(campaign.created_at) }} ·
                {{ campaign.request_id }}
              </p>
            </div>
            <div class="d-flex flex-wrap mt-4 mt-md-0" style="gap: 8px">
              <VBtn
                variant="text"
                color="primary"
                :prepend-icon="mdiRefresh"
                :loading="refreshing"
                :disabled="refreshing"
                @click="refreshAll(false)"
              >
                Refresh
              </VBtn>
              <VBtn
                v-if="failedCount > 0"
                color="error"
                variant="tonal"
                rounded="pill"
                :prepend-icon="mdiRefresh"
                :disabled="resending"
                @click="openResendDialog"
              >
                Resend failed ({{ failedCount }})
              </VBtn>
            </div>
          </div>

          <VCard class="sg-card" rounded="xl" variant="flat">
            <VCardText>
              <CampaignProgress :campaign="campaign" />
            </VCardText>
          </VCard>

          <div class="d-flex flex-wrap align-center mt-6 mb-4" style="gap: 8px">
            <VBtn
              v-for="filter in statusFilters"
              :key="filter.value"
              class="sg-chip"
              :class="{ 'sg-chip--on': statusFilter === filter.value }"
              rounded="pill"
              variant="flat"
              @click="statusFilter = filter.value"
            >
              {{ filter.title }}
            </VBtn>
          </div>

          <VAlert
            v-if="errorMessage && messages.length > 0"
            variant="tonal"
            prominent
            type="warning"
            class="mb-4"
          >
            <h6 class="text-title-large font-weight-bold">
              {{ errorMessage }}
            </h6>
          </VAlert>

          <div
            v-if="loading && messages.length === 0"
            class="py-12 text-center"
          >
            <VProgressCircular indeterminate color="primary" size="32" />
          </div>

          <div
            v-else-if="messages.length === 0"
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
            <h3 class="text-headline-medium mt-6 mb-2">
              No messages with this status
            </h3>
            <p class="text-medium-emphasis mt-0 mb-0">
              Try another status filter.
            </p>
          </div>

          <VTable v-else density="comfortable" class="campaign-messages">
            <thead>
              <tr class="text-uppercase text-medium-emphasis">
                <th class="text-left">Recipient</th>
                <th class="text-left">Status</th>
                <th class="text-left">Failure reason</th>
                <th class="text-left">Phone / SIM</th>
                <th class="text-left">Sent</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="message in messages" :key="message.id">
                <td>
                  <div class="font-weight-bold">
                    {{ recipientLabel(message) }}
                  </div>
                  <div
                    v-if="contactName(message)"
                    class="text-caption text-medium-emphasis"
                  >
                    {{ formatPhoneNumber(message.contact) }}
                  </div>
                </td>
                <td>
                  <VChip
                    :color="statusColor(message.status)"
                    size="small"
                    variant="outlined"
                    :prepend-icon="statusIcon(message.status)"
                  >
                    {{ capitalize(message.status) }}
                  </VChip>
                </td>
                <td class="campaign-messages__reason">
                  <span
                    v-if="message.failure_reason"
                    :title="message.failure_reason"
                  >
                    {{ failureReasonLabel(message.failure_reason) }}
                  </span>
                  <span v-else class="text-medium-emphasis">—</span>
                </td>
                <td>
                  <div>{{ phoneLabel(message) }}</div>
                  <div class="text-caption text-medium-emphasis">
                    {{ simLabel(message) }}
                  </div>
                </td>
                <td>
                  {{ formatTimestamp(message.sent_at ?? message.created_at) }}
                </td>
              </tr>
            </tbody>
          </VTable>

          <div v-if="hasMore" class="text-center mt-6">
            <VBtn
              color="primary"
              variant="tonal"
              rounded="pill"
              :loading="loadingMore"
              :disabled="loadingMore"
              @click="loadMore"
            >
              Load more
            </VBtn>
          </div>
        </template>
      </VContainer>
    </div>

    <VDialog v-model="resendDialog" max-width="480" opacity="0.9">
      <VCard>
        <VCardTitle>Resend failed messages?</VCardTitle>
        <VCardText class="text-medium-emphasis">
          Queue
          <strong>{{ failedCount }} failed or expired messages</strong>
          from
          <strong>{{
            campaign ? cleanCampaignName(campaign.request_id) : ''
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
            @click="confirmResend"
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

<style lang="scss" scoped>
.campaign-messages__reason {
  max-width: 340px;
  font-size: 13px;
  line-height: 1.4;
  overflow-wrap: anywhere;
}
</style>
