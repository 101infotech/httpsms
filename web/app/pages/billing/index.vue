<script setup lang="ts">
import { mdiArrowLeft, mdiCallMade, mdiCallReceived } from '@mdi/js'

definePageMeta({
  middleware: ['auth'],
})

useHead({
  title: 'Usage - Saubhagya SMS',
})

const { lgAndUp } = useVDisplay()
const { formatDecimal } = useFilters()
const billingStore = useBillingStore()

const loading = ref(true)

async function loadData() {
  try {
    await Promise.all([
      billingStore.loadBillingUsage(),
      billingStore.loadBillingUsageHistory(),
    ])
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  await loadData()
})
</script>

<template>
  <VContainer fluid class="px-0 pt-0" :class="{ 'fill-height': lgAndUp }">
    <div class="w-100 h-100">
      <VAppBar>
        <VBtn icon to="/threads">
          <VIcon :icon="mdiArrowLeft" />
        </VBtn>
        <VToolbarTitle>Usage</VToolbarTitle>
        <VProgressLinear
          color="primary"
          :active="loading"
          :indeterminate="loading"
          absolute
          location="bottom"
        />
      </VAppBar>
      <VContainer>
        <VRow>
          <VCol cols="12" md="9" offset-md="1" xl="8" offset-xl="2">
            <h4 class="text-headline-large mb-3 mt-0">Plan</h4>
            <VAlert type="info" :icon="false" variant="tonal" prominent>
              <h1 class="text-title-large mt-0 mb-0 font-weight-bold">
                Unlimited
              </h1>
              <p class="text-medium-emphasis mt-1 mb-0">
                This instance has no message limits.
              </p>
            </VAlert>

            <!-- Current period usage -->
            <h4 class="text-headline-large mb-3 mt-8">Current Usage</h4>
            <p class="text-medium-emphasis">
              Messages sent and received from
              <v-code v-if="billingStore.billingUsage" class="font-weight-bold">
                <BillingDateOrdinal
                  :value="billingStore.billingUsage.start_timestamp"
                />
              </v-code>
              to
              <v-code v-if="billingStore.billingUsage" class="font-weight-bold">
                <BillingDateOrdinal
                  :value="billingStore.billingUsage.end_timestamp"
                />
              </v-code>
              .
            </p>
            <VRow v-if="billingStore.billingUsage">
              <VCol cols="12" md="6">
                <VAlert
                  type="info"
                  variant="tonal"
                  :icon="mdiCallMade"
                  prominent
                >
                  <h2 class="text-headline-large my-0">
                    {{ formatDecimal(billingStore.billingUsage.sent_messages) }}
                  </h2>
                  <p class="text-medium-emphasis mt-n1">Messages Sent</p>
                </VAlert>
              </VCol>
              <VCol cols="12" md="6">
                <VAlert
                  type="warning"
                  variant="tonal"
                  :icon="mdiCallReceived"
                  prominent
                >
                  <h2 class="text-headline-large font-weight-bold my-0">
                    {{
                      formatDecimal(billingStore.billingUsage.received_messages)
                    }}
                  </h2>
                  <p class="text-medium-emphasis mt-n1">Messages Received</p>
                </VAlert>
              </VCol>
            </VRow>

            <!-- Usage History -->
            <h4 class="text-headline-large mb-3 mt-8">Usage History</h4>
            <p class="text-medium-emphasis">
              Sent and received messages for the past 12 billing periods
            </p>
            <VTable density="comfortable">
              <thead>
                <tr class="text-uppercase text-medium-emphasis">
                  <th class="text-left">Start Date</th>
                  <th class="text-left">End Date</th>
                  <th class="text-left">
                    Sent
                    <span v-if="lgAndUp">Messages</span>
                  </th>
                  <th class="text-left">
                    Received
                    <span v-if="lgAndUp">Messages</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="billingUsage in billingStore.billingUsageHistory"
                  :key="billingUsage.id"
                >
                  <td>
                    <BillingDateOrdinal :value="billingUsage.start_timestamp" />
                  </td>
                  <td>
                    <BillingDateOrdinal :value="billingUsage.end_timestamp" />
                  </td>
                  <td>{{ formatDecimal(billingUsage.sent_messages) }}</td>
                  <td>{{ formatDecimal(billingUsage.received_messages) }}</td>
                </tr>
              </tbody>
            </VTable>
          </VCol>
        </VRow>
      </VContainer>
    </div>
  </VContainer>
</template>
