<script setup lang="ts">
import {
  mdiAccountGroupOutline,
  mdiAccountPlus,
  mdiAlertCircleOutline,
  mdiArrowLeft,
  mdiClose,
  mdiDelete,
  mdiDotsVertical,
  mdiFileUpload,
  mdiFilterRemoveOutline,
  mdiFilterVariant,
  mdiMessageOffOutline,
  mdiAccountMultipleCheckOutline,
  mdiContentSaveOutline,
  mdiPlus,
  mdiMagnify,
  mdiPencilOutline,
  mdiPhoneCheck,
  mdiEmailCheckOutline,
  mdiSquareEditOutline,
  mdiTagOutline,
  mdiTrashCanOutline,
} from '@mdi/js'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type {
  EntitiesContact,
  EntitiesContactFilter,
  EntitiesContactGroup,
  EntitiesSegment,
} from '~~/shared/types/api'
import { useContactsStore } from '~/stores/contacts'
import { useFilters } from '~/composables/useFilters'
import { toApiError } from '~/utils/api-error'
import {
  CONTACT_AREAS,
  CONTACT_STAGES,
  areaTitle,
  emptyContactFilters,
  hasContactFilters,
  stageColor,
  stageTitle,
} from '~/utils/contact-audience'

definePageMeta({
  middleware: ['auth'],
})

useHead({
  title: 'Contacts - Saubhagya SMS',
})

const contactsStore = useContactsStore()
const { formatPhoneNumber, formatTimestamp, humanizeTimeShort } = useFilters()

const headers = [
  { title: 'Name', key: 'name', sortable: true },
  { title: 'Phone Numbers', key: 'phone_numbers', sortable: false },
  { title: 'Stage', key: 'stage', sortable: false },
  { title: 'Brands & interests', key: 'audience', sortable: false },
  { title: 'Area', key: 'area', sortable: false },
  { title: 'Updated', key: 'updated_at', sortable: true },
  { title: 'Actions', key: 'actions', sortable: false, align: 'end' as const },
]

const itemsPerPageOptions = [
  { value: 10, title: '10' },
  { value: 25, title: '25' },
  { value: 50, title: '50' },
  { value: 100, title: '100' },
]

const contactDialog = ref(false)
const deleteDialog = ref(false)
const importDialog = ref(false)
const saving = ref(false)

// Server-driven pagination state for VDataTableServer.
const page = ref(1)
const itemsPerPage = ref(10)
const sortBy = ref<{ key: string; order: 'asc' | 'desc' }[]>([
  { key: 'updated_at', order: 'desc' },
])
// initialLoadComplete gates the table's initial @update:options emit so the
// first fetch is driven by onMounted rather than firing twice on mount.
const initialLoadComplete = ref(false)

const editingContact = ref<EntitiesContact | null>(null)
const pendingDelete = ref<EntitiesContact | null>(null)

const groupRenameDialog = ref(false)
const groupDeleteDialog = ref(false)
const groupRenameTarget = ref<EntitiesContactGroup | null>(null)
const groupPendingDelete = ref<EntitiesContactGroup | null>(null)
const groupName = ref('')

const importFile = ref<File | null>(null)
const importErrors = ref<string[]>([])

let searchTimer: ReturnType<typeof setTimeout> | undefined

const searchTerm = computed({
  get: () => contactsStore.search,
  set: (value: string | null) => {
    contactsStore.search = value ?? ''
  },
})

function countOf(
  list: { value: string; count: number }[] | undefined,
  value: string,
): number {
  return list?.find((item) => item.value === value)?.count ?? 0
}

function withCounts(list: { value: string; count: number }[] | undefined) {
  return (list ?? [])
    .filter((item) => item.value)
    .map((item) => ({
      title: `${item.value} (${item.count.toLocaleString()})`,
      value: item.value,
    }))
}

const brandOptions = computed(() => withCounts(contactsStore.facets?.brands))
const interestOptions = computed(() =>
  withCounts(contactsStore.facets?.interests),
)
const stageOptions = computed(() =>
  CONTACT_STAGES.map((stage) => ({
    title: `${stage.title} (${countOf(contactsStore.facets?.stages, stage.value).toLocaleString()})`,
    value: stage.value,
  })),
)
const areaOptions = computed(() =>
  CONTACT_AREAS.map((area) => ({
    title: `${area.title} (${countOf(
      contactsStore.facets?.areas,
      area.value === 'unknown' ? '' : area.value,
    ).toLocaleString()})`,
    value: area.value,
  })),
)
const consentOptions = computed(() => {
  const facets = contactsStore.facets
  const optedOut = facets?.opted_out ?? 0
  return [
    {
      title: `Subscribed (${((facets?.total ?? 0) - optedOut).toLocaleString()})`,
      value: 'subscribed',
    },
    { title: `Opted out (${optedOut.toLocaleString()})`, value: 'opted_out' },
  ]
})

const filtersActive = computed(() => hasContactFilters(contactsStore.filters))

const segmentDialog = ref(false)
const segmentEditing = ref<EntitiesSegment | null>(null)
const segmentInitialFilter = ref<Partial<EntitiesContactFilter> | null>(null)
const segmentDeleteDialog = ref(false)
const segmentPendingDelete = ref<EntitiesSegment | null>(null)

const activeSegment = computed(
  () =>
    contactsStore.segments.find((item) => item.id === contactsStore.segment) ??
    null,
)

function selectSegment(id: string | null) {
  if (contactsStore.segment === id) return
  contactsStore.segment = id
  resetToFirstPageAndFetch()
}

function openNewSegment(fromFilters: boolean) {
  segmentEditing.value = null
  const current = contactsStore.filters
  segmentInitialFilter.value = fromFilters
    ? {
        brands: current.brand ? [current.brand] : [],
        interests: current.interest ? [current.interest] : [],
        stages: current.stage ? [current.stage] : [],
        areas: current.area ? [current.area] : [],
        groups: contactsStore.group ? [contactsStore.group] : [],
        consent: current.consent ?? '',
      }
    : null
  segmentDialog.value = true
}

function openEditSegment(segment: EntitiesSegment) {
  segmentEditing.value = segment
  segmentInitialFilter.value = null
  segmentDialog.value = true
}

function onSegmentSaved(segment: EntitiesSegment) {
  if (!segmentEditing.value) {
    // Show the new segment's contacts in place of the filters it came from.
    contactsStore.filters = emptyContactFilters()
    contactsStore.group = null
    contactsStore.segment = segment.id
    resetToFirstPageAndFetch()
  }
}

function openDeleteSegment(segment: EntitiesSegment) {
  segmentPendingDelete.value = segment
  segmentDeleteDialog.value = true
}

async function confirmDeleteSegment() {
  const target = segmentPendingDelete.value
  if (!target) return
  saving.value = true
  try {
    await contactsStore.deleteSegment(target.id)
    segmentDeleteDialog.value = false
    segmentPendingDelete.value = null
  } catch {
    // The store already surfaced the failure via a notification.
  } finally {
    saving.value = false
  }
}

function clearFilters() {
  contactsStore.filters = emptyContactFilters()
}

function resetToFirstPageAndFetch() {
  if (page.value !== 1) {
    page.value = 1
  } else {
    fetchContacts()
  }
}

watch(
  () => ({ ...contactsStore.filters }),
  (next, previous) => {
    if (JSON.stringify(next) !== JSON.stringify(previous)) {
      resetToFirstPageAndFetch()
    }
  },
)

function openAdd() {
  editingContact.value = null
  contactDialog.value = true
}

function openEdit(contact: EntitiesContact) {
  editingContact.value = contact
  contactDialog.value = true
}

function openDelete(contact: EntitiesContact) {
  pendingDelete.value = contact
  deleteDialog.value = true
}

function openImport() {
  importFile.value = null
  importErrors.value = []
  importDialog.value = true
}

function selectGroup(name: string | null) {
  if (contactsStore.group === name) {
    return
  }
  contactsStore.group = name
  // A new group filter always resets to the first page. If we are already on
  // page 1 the page ref does not change, so fetch directly; otherwise the
  // reset drives the fetch via the table's update:options handler.
  if (page.value !== 1) {
    page.value = 1
  } else {
    fetchContacts()
  }
}

function openRenameGroup(group: EntitiesContactGroup) {
  groupRenameTarget.value = group
  groupName.value = group.name
  groupRenameDialog.value = true
}

async function confirmRenameGroup() {
  const target = groupRenameTarget.value
  const name = groupName.value.trim()
  if (!target || !name) {
    return
  }
  saving.value = true
  try {
    await contactsStore.renameGroup(target.name, name)
    groupRenameDialog.value = false
    groupRenameTarget.value = null
  } catch {
    // The store already surfaced the failure via a notification.
  } finally {
    saving.value = false
  }
}

function openDeleteGroup(group: EntitiesContactGroup) {
  groupPendingDelete.value = group
  groupDeleteDialog.value = true
}

async function confirmDeleteGroup() {
  const target = groupPendingDelete.value
  if (!target) {
    return
  }
  saving.value = true
  try {
    await contactsStore.deleteGroup(target.name)
    groupDeleteDialog.value = false
    groupPendingDelete.value = null
  } catch {
    // The store already surfaced the failure via a notification.
  } finally {
    saving.value = false
  }
}

function fieldErrorsFromApi(error: unknown): string[] {
  const data = toApiError(error).data?.data
  if (!data || typeof data !== 'object') {
    return []
  }
  return Object.values(data).flat()
}

async function confirmDelete() {
  if (!pendingDelete.value?.id) {
    return
  }
  saving.value = true
  try {
    await contactsStore.deleteContact(pendingDelete.value.id)
    deleteDialog.value = false
    pendingDelete.value = null
  } catch {
    // The store already surfaced the failure via a notification.
  } finally {
    saving.value = false
  }
}

async function submitImport() {
  if (!importFile.value) {
    return
  }
  importErrors.value = []
  saving.value = true
  try {
    await contactsStore.uploadCsv(importFile.value)
    importDialog.value = false
    importFile.value = null
  } catch (error: unknown) {
    // The store already surfaced a toast; keep the row-indexed messages inline
    // so the user can see exactly which CSV rows failed validation.
    importErrors.value = fieldErrorsFromApi(error)
  } finally {
    saving.value = false
  }
}

function fetchContacts() {
  const skip = (page.value - 1) * itemsPerPage.value
  const sort = sortBy.value[0]
  return contactsStore
    .loadContacts({
      force: true,
      skip,
      limit: itemsPerPage.value,
      sortBy: sort?.key === 'name' ? 'name' : 'updated_at',
      sortDescending: sort ? sort.order === 'desc' : true,
      group: contactsStore.group,
      filters: { ...contactsStore.filters },
      segment: contactsStore.segment,
    })
    .catch(() => {
      // The store already surfaced the failure via a notification.
    })
}

function onUpdateOptions(options: {
  page: number
  itemsPerPage: number
  sortBy: { key: string; order: 'asc' | 'desc' }[]
}) {
  page.value = options.page
  itemsPerPage.value = options.itemsPerPage
  sortBy.value = options.sortBy.length
    ? options.sortBy
    : [{ key: 'updated_at', order: 'desc' }]

  // Ignore the initial emit fired while the table mounts; onMounted owns the
  // first fetch so the request is not duplicated.
  if (!initialLoadComplete.value) {
    return
  }
  fetchContacts()
}

watch(
  () => contactsStore.search,
  () => {
    if (searchTimer) {
      clearTimeout(searchTimer)
    }
    searchTimer = setTimeout(() => {
      // A new query always resets to the first page. If we are already on
      // page 1 the page ref does not change, so no @update:options fires and
      // we fetch directly; otherwise resetting the page drives the fetch via
      // onUpdateOptions. Either way exactly one request is made.
      if (page.value !== 1) {
        page.value = 1
      } else {
        fetchContacts()
      }
    }, 350)
  },
)

onMounted(() => {
  initialLoadComplete.value = true
  void contactsStore.loadGroups().catch(() => {
    // The contact list still works when groups cannot be loaded.
  })
  void contactsStore.loadFacets().catch(() => {
    // The contact list still works without filter counts.
  })
  void contactsStore.loadSegments().catch(() => {
    // The contact list still works without saved segments.
  })
  fetchContacts()
})

onBeforeUnmount(() => {
  if (searchTimer) {
    clearTimeout(searchTimer)
  }
})
</script>

<template>
  <VContainer fluid class="px-0 pt-0">
    <VAppBar>
      <VBtn icon to="/threads" aria-label="Back to messages">
        <VIcon :icon="mdiArrowLeft" />
      </VBtn>
      <VToolbarTitle>Contacts</VToolbarTitle>
      <VProgressLinear
        :active="contactsStore.loading"
        :indeterminate="contactsStore.loading"
        color="primary"
        location="bottom"
        absolute
      />
    </VAppBar>

    <VContainer class="pt-0">
      <VRow>
        <VCol cols="12">
          <div class="d-flex align-center">
            <h1 class="text-display-large mb-1">Contacts</h1>
            <VSpacer />
            <div class="mt-12">
              <VBtn
                variant="tonal"
                class="ml-4 mb-4"
                :prepend-icon="mdiFileUpload"
                @click="openImport"
              >
                Import CSV
              </VBtn>
              <VBtn
                class="ml-4 mb-4"
                color="primary"
                variant="flat"
                :prepend-icon="mdiAccountPlus"
                @click="openAdd"
              >
                Add Contact
              </VBtn>
            </div>
          </div>
          <p class="text-medium-emphasis mb-6">
            Use Saubhagya SMS as a lightweight CRM by adding your contacts here.
            Your message threads will show contact names instead of phone
            numbers, making conversations easier to recognize and manage. Add
            contacts individually, or fill in our
            <a
              class="text-decoration-none hover:text-decoration-underline"
              href="/templates/httpsms-contacts.csv"
              download
              >CSV template</a
            >
            and upload it to import your contact list in bulk.
          </p>

          <VTextField
            v-model="searchTerm"
            :prepend-inner-icon="mdiMagnify"
            label="Search by name, business, phone number or email"
            variant="outlined"
            density="compact"
            autocomplete="search-query"
            clearable
            color="primary"
            hide-details
            class="mb-4"
          />

          <div class="d-flex flex-wrap align-center mb-3" style="gap: 8px">
            <div class="d-flex align-center text-medium-emphasis mr-1">
              <VIcon
                :icon="mdiAccountMultipleCheckOutline"
                size="small"
                class="mr-1"
              />
              <span class="text-label-large">Segments</span>
            </div>
            <VBtn
              v-if="contactsStore.segments.length"
              class="sg-chip"
              :class="{ 'sg-chip--on': contactsStore.segment === null }"
              rounded="pill"
              variant="flat"
              @click="selectSegment(null)"
            >
              All contacts
            </VBtn>
            <div
              v-for="item in contactsStore.segments"
              :key="item.id"
              class="d-flex align-center"
            >
              <VTooltip
                :text="
                  item.description ||
                  `${item.sendable_count.toLocaleString()} can receive SMS`
                "
              >
                <template #activator="{ props }">
                  <VBtn
                    v-bind="props"
                    class="sg-chip"
                    :class="{
                      'sg-chip--on': contactsStore.segment === item.id,
                    }"
                    rounded="pill"
                    variant="flat"
                    @click="selectSegment(item.id)"
                  >
                    {{ item.name }}
                    <span class="sg-group-count">{{
                      item.count.toLocaleString()
                    }}</span>
                  </VBtn>
                </template>
              </VTooltip>
              <VMenu location="bottom end">
                <template #activator="{ props }">
                  <VBtn
                    v-bind="props"
                    :icon="mdiDotsVertical"
                    variant="text"
                    size="x-small"
                    density="comfortable"
                    :aria-label="`Actions for segment ${item.name}`"
                  />
                </template>
                <VList density="compact">
                  <VListItem
                    :prepend-icon="mdiPencilOutline"
                    title="Edit segment"
                    @click="openEditSegment(item)"
                  />
                  <VListItem
                    :prepend-icon="mdiTrashCanOutline"
                    title="Delete segment"
                    @click="openDeleteSegment(item)"
                  />
                </VList>
              </VMenu>
            </div>
            <VBtn
              variant="text"
              color="primary"
              :prepend-icon="mdiPlus"
              @click="openNewSegment(false)"
            >
              New segment
            </VBtn>
          </div>

          <div class="d-flex flex-wrap align-center mb-2" style="gap: 8px">
            <div class="d-flex align-center text-medium-emphasis mr-1">
              <VIcon :icon="mdiFilterVariant" size="small" class="mr-1" />
              <span class="text-label-large">Filter</span>
            </div>
            <VSelect
              v-model="contactsStore.filters.brand"
              :items="brandOptions"
              label="Brand"
              variant="outlined"
              density="compact"
              clearable
              hide-details
              class="sg-filter"
            />
            <VAutocomplete
              v-model="contactsStore.filters.interest"
              :items="interestOptions"
              label="Interest"
              variant="outlined"
              density="compact"
              clearable
              hide-details
              class="sg-filter"
            />
            <VSelect
              v-model="contactsStore.filters.stage"
              :items="stageOptions"
              label="Stage"
              variant="outlined"
              density="compact"
              clearable
              hide-details
              class="sg-filter"
            />
            <VSelect
              v-model="contactsStore.filters.area"
              :items="areaOptions"
              label="Area"
              variant="outlined"
              density="compact"
              clearable
              hide-details
              class="sg-filter"
            />
            <VSelect
              v-model="contactsStore.filters.consent"
              :items="consentOptions"
              label="SMS"
              variant="outlined"
              density="compact"
              clearable
              hide-details
              class="sg-filter"
            />
            <VBtn
              v-if="filtersActive"
              variant="text"
              :prepend-icon="mdiFilterRemoveOutline"
              @click="clearFilters"
            >
              Clear
            </VBtn>
            <VBtn
              v-if="filtersActive || contactsStore.group"
              variant="tonal"
              color="primary"
              :prepend-icon="mdiContentSaveOutline"
              @click="openNewSegment(true)"
            >
              Save as segment
            </VBtn>
          </div>
          <p class="text-body-2 text-medium-emphasis mb-4">
            <template v-if="activeSegment">
              Segment <strong>{{ activeSegment.name }}</strong>{{
                filtersActive || searchTerm ? ' (narrowed by filters)' : ''
              }}: {{ contactsStore.total.toLocaleString() }} contacts
            </template>
            <template
              v-else-if="filtersActive || contactsStore.group || searchTerm"
            >
              {{ contactsStore.total.toLocaleString() }} of
              {{ (contactsStore.facets?.total ?? 0).toLocaleString() }}
              contacts match
            </template>
            <template v-else>
              {{
                (
                  contactsStore.facets?.total ?? contactsStore.total
                ).toLocaleString()
              }}
              contacts
            </template>
            <template v-if="contactsStore.facets?.opted_out">
              · {{ contactsStore.facets.opted_out.toLocaleString() }} opted out
              of SMS
            </template>
          </p>

          <div
            v-if="contactsStore.groups.length"
            class="d-flex flex-wrap align-center mb-4"
            style="gap: 8px"
          >
            <div class="d-flex align-center text-medium-emphasis mr-1">
              <VIcon :icon="mdiTagOutline" size="small" class="mr-1" />
              <span class="text-label-large">Groups</span>
            </div>
            <VBtn
              class="sg-chip"
              :class="{ 'sg-chip--on': contactsStore.group === null }"
              rounded="pill"
              variant="flat"
              @click="selectGroup(null)"
            >
              All
            </VBtn>
            <div
              v-for="group in contactsStore.groups"
              :key="group.name"
              class="d-flex align-center"
            >
              <VBtn
                class="sg-chip"
                :class="{ 'sg-chip--on': contactsStore.group === group.name }"
                rounded="pill"
                variant="flat"
                @click="selectGroup(group.name)"
              >
                {{ group.name }}
                <span class="sg-group-count">{{ group.count }}</span>
              </VBtn>
              <VMenu location="bottom end">
                <template #activator="{ props }">
                  <VBtn
                    v-bind="props"
                    :icon="mdiDotsVertical"
                    variant="text"
                    size="x-small"
                    density="comfortable"
                    :aria-label="`Actions for group ${group.name}`"
                  />
                </template>
                <VList density="compact">
                  <VListItem
                    :prepend-icon="mdiPencilOutline"
                    title="Rename group"
                    @click="openRenameGroup(group)"
                  />
                  <VListItem
                    :prepend-icon="mdiTrashCanOutline"
                    title="Delete group"
                    @click="openDeleteGroup(group)"
                  />
                </VList>
              </VMenu>
            </div>
          </div>

          <VDataTableServer
            v-model:page="page"
            v-model:items-per-page="itemsPerPage"
            v-model:sort-by="sortBy"
            :headers="headers"
            :header-props="{
              class: 'text-uppercase text-medium-emphasis',
            }"
            :items="contactsStore.contacts"
            :items-length="contactsStore.total"
            :loading="contactsStore.loading"
            :items-per-page-options="itemsPerPageOptions"
            item-value="id"
            hover
            loading-text="Loading contacts…"
            @update:options="onUpdateOptions"
          >
            <template #[`item.name`]="{ item }">
              <div class="d-flex flex-column py-2">
                <span class="font-weight-medium">{{ item.name }}</span>
                <span
                  v-if="item.business_name && item.business_name !== item.name"
                  class="text-caption text-medium-emphasis"
                >
                  {{ item.business_name }}
                </span>
                <span
                  v-for="email in item.emails ?? []"
                  :key="email"
                  class="d-flex align-center text-caption text-medium-emphasis"
                >
                  <VIcon
                    :icon="mdiEmailCheckOutline"
                    size="x-small"
                    class="mr-1"
                  />
                  {{ email }}
                </span>
              </div>
            </template>

            <template #[`item.stage`]="{ item }">
              <div class="d-flex flex-column align-start ga-1 py-2">
                <VChip
                  :color="stageColor(item.stage)"
                  size="small"
                  variant="tonal"
                  label
                >
                  {{ stageTitle(item.stage) }}
                </VChip>
                <VTooltip
                  v-if="item.opted_out_at"
                  :text="item.opt_out_reason || 'Opted out of marketing SMS'"
                >
                  <template #activator="{ props }">
                    <VChip
                      v-bind="props"
                      color="error"
                      size="small"
                      variant="outlined"
                      label
                      :prepend-icon="mdiMessageOffOutline"
                    >
                      No SMS
                    </VChip>
                  </template>
                </VTooltip>
              </div>
            </template>

            <template #[`item.audience`]="{ item }">
              <div
                v-if="item.brands?.length || item.interests?.length"
                class="d-flex flex-wrap ga-1 py-2"
                style="max-width: 320px"
              >
                <VChip
                  v-for="brand in item.brands ?? []"
                  :key="`b-${brand}`"
                  size="small"
                  color="primary"
                  variant="flat"
                >
                  {{ brand }}
                </VChip>
                <VChip
                  v-for="interest in item.interests ?? []"
                  :key="`i-${interest}`"
                  size="small"
                  variant="outlined"
                >
                  {{ interest }}
                </VChip>
              </div>
              <span v-else class="text-medium-emphasis">—</span>
            </template>

            <template #[`item.area`]="{ item }">
              <span
                :class="{ 'text-medium-emphasis': !item.area }"
                class="text-body-2"
              >
                {{ areaTitle(item.area) }}
              </span>
              <div
                v-if="item.properties?.City"
                class="text-caption text-medium-emphasis"
              >
                {{ item.properties.City }}
              </div>
            </template>

            <template #[`item.phone_numbers`]="{ item }">
              <div
                v-if="item.phone_numbers?.length"
                class="d-flex flex-column ga-1 py-2"
              >
                <div
                  v-for="phone in item.phone_numbers ?? []"
                  :key="phone"
                  class="d-flex"
                >
                  <VIcon
                    :icon="mdiPhoneCheck"
                    size="small"
                    color="info"
                    class="mr-1 text-medium-emphasis"
                  />
                  {{ formatPhoneNumber(phone) }}
                </div>
              </div>
              <span v-else class="text-medium-emphasis">—</span>
            </template>

            <template #[`item.updated_at`]="{ item }">
              <VTooltip :text="formatTimestamp(item.updated_at)">
                <template #activator="{ props }">
                  <span v-bind="props" class="text-medium-emphasis">
                    {{ humanizeTimeShort(item.updated_at) }}
                  </span>
                </template>
              </VTooltip>
            </template>

            <template #[`item.actions`]="{ item }">
              <div class="d-flex justify-end">
                <VBtn
                  :icon="mdiSquareEditOutline"
                  variant="text"
                  class="mr-2"
                  density="comfortable"
                  aria-label="Edit contact"
                  @click="openEdit(item)"
                />
                <VBtn
                  :icon="mdiDelete"
                  variant="text"
                  density="comfortable"
                  color="error"
                  aria-label="Delete contact"
                  @click="openDelete(item)"
                />
              </div>
            </template>

            <template #no-data>
              <div class="text-center py-12">
                <VIcon
                  :icon="mdiAccountGroupOutline"
                  size="64"
                  class="text-medium-emphasis mb-3"
                />
                <p class="text-title-medium mb-1">
                  {{
                    searchTerm || filtersActive || contactsStore.segment
                      ? 'No contacts match your search or filters'
                      : contactsStore.group
                        ? 'No contacts in this group'
                        : 'No contacts yet'
                  }}
                </p>
                <p class="text-medium-emphasis mb-4">
                  {{
                    searchTerm || filtersActive
                      ? 'Try a different search, or clear the filters.'
                      : contactsStore.group
                        ? 'Assign this group to a contact or choose another group.'
                        : 'Add your first contact or import them from a CSV file.'
                  }}
                </p>
                <VBtn
                  v-if="
                    !searchTerm &&
                    !contactsStore.group &&
                    !filtersActive &&
                    !contactsStore.segment
                  "
                  color="primary"
                  variant="flat"
                  :prepend-icon="mdiAccountPlus"
                  @click="openAdd"
                >
                  Add Contact
                </VBtn>
              </div>
            </template>
          </VDataTableServer>
        </VCol>
      </VRow>
    </VContainer>

    <ContactDialog v-model="contactDialog" :contact="editingContact" />
    <SegmentDialog
      v-model="segmentDialog"
      :segment="segmentEditing"
      :initial-filter="segmentInitialFilter"
      @saved="onSegmentSaved"
    />

    <!-- Delete segment dialog -->
    <VDialog v-model="segmentDeleteDialog" max-width="480" opacity="0.9">
      <VCard>
        <VCardTitle class="d-flex align-center">
          <span>Delete Segment</span>
          <VSpacer />
          <VBtn
            :icon="mdiClose"
            variant="text"
            color="warning"
            size="small"
            aria-label="Close dialog"
            @click="segmentDeleteDialog = false"
          />
        </VCardTitle>
        <VCardText class="mt-n2 text-medium-emphasis">
          Delete the segment
          <v-code>{{ segmentPendingDelete?.name }}</v-code>? Only the saved
          filter is removed; the contacts are kept.
        </VCardText>
        <VCardActions class="mb-2">
          <VBtn
            color="error"
            variant="flat"
            :prepend-icon="mdiDelete"
            :loading="saving"
            :disabled="saving"
            @click="confirmDeleteSegment"
          >
            Delete Segment
          </VBtn>
          <VSpacer />
          <VBtn
            color="warning"
            variant="text"
            @click="segmentDeleteDialog = false"
          >
            Close
          </VBtn>
        </VCardActions>
      </VCard>
    </VDialog>

    <!-- Rename group dialog -->
    <VDialog v-model="groupRenameDialog" max-width="480" opacity="0.9">
      <VCard>
        <VCardTitle class="d-flex align-center">
          <span>Rename Group</span>
          <VSpacer />
          <VBtn
            :icon="mdiClose"
            variant="text"
            color="warning"
            size="small"
            aria-label="Close dialog"
            @click="groupRenameDialog = false"
          />
        </VCardTitle>
        <VCardText class="mt-n2">
          <p class="text-medium-emphasis mb-4">
            Rename
            <v-code>{{ groupRenameTarget?.name }}</v-code>
            on every contact that uses it.
          </p>
          <VTextField
            v-model="groupName"
            label="New group name"
            variant="outlined"
            density="comfortable"
            :prepend-inner-icon="mdiTagOutline"
            autofocus
            hide-details
            @keyup.enter="confirmRenameGroup"
          />
        </VCardText>
        <VCardActions class="mb-2">
          <VBtn
            color="primary"
            variant="flat"
            :prepend-icon="mdiPencilOutline"
            :loading="saving"
            :disabled="saving || !groupName.trim()"
            @click="confirmRenameGroup"
          >
            Rename Group
          </VBtn>
          <VSpacer />
          <VBtn
            color="warning"
            variant="text"
            @click="groupRenameDialog = false"
          >
            Close
          </VBtn>
        </VCardActions>
      </VCard>
    </VDialog>

    <!-- Delete group dialog -->
    <VDialog v-model="groupDeleteDialog" max-width="480" opacity="0.9">
      <VCard>
        <VCardTitle class="d-flex align-center">
          <span>Delete Group</span>
          <VSpacer />
          <VBtn
            :icon="mdiClose"
            variant="text"
            color="warning"
            size="small"
            aria-label="Close dialog"
            @click="groupDeleteDialog = false"
          />
        </VCardTitle>
        <VCardText class="mt-n2 text-medium-emphasis">
          Remove the group
          <v-code>{{ groupPendingDelete?.name }}</v-code>
          from all contacts? The contacts themselves are kept.
        </VCardText>
        <VCardActions class="mb-2">
          <VBtn
            color="error"
            variant="flat"
            :prepend-icon="mdiDelete"
            :loading="saving"
            :disabled="saving"
            @click="confirmDeleteGroup"
          >
            Delete Group
          </VBtn>
          <VSpacer />
          <VBtn
            color="warning"
            variant="text"
            @click="groupDeleteDialog = false"
          >
            Close
          </VBtn>
        </VCardActions>
      </VCard>
    </VDialog>

    <!-- Delete contact dialog -->
    <VDialog v-model="deleteDialog" max-width="480" opacity="0.9">
      <VCard>
        <VCardTitle class="d-flex align-center">
          <span>Delete Contact</span>
          <VSpacer />
          <VBtn
            :icon="mdiClose"
            variant="text"
            color="warning"
            size="small"
            aria-label="Close dialog"
            @click="deleteDialog = false"
          />
        </VCardTitle>
        <VCardText class="mt-n2 text-medium-emphasis">
          Are you sure you want to delete
          <v-code>{{ pendingDelete?.name }}</v-code>? This action cannot be
          undone.
        </VCardText>
        <VCardActions class="mb-2">
          <VBtn
            color="error"
            variant="flat"
            :prepend-icon="mdiDelete"
            :loading="saving"
            :disabled="saving"
            @click="confirmDelete"
          >
            Delete Contact
          </VBtn>
          <VSpacer />
          <VBtn color="warning" variant="text" @click="deleteDialog = false">
            Close
          </VBtn>
        </VCardActions>
      </VCard>
    </VDialog>

    <!-- Import CSV dialog -->
    <VDialog v-model="importDialog" max-width="600" opacity="0.9">
      <VCard>
        <VCardTitle class="d-flex align-center">
          <span>Import Contacts from CSV</span>
          <VSpacer />
          <VBtn
            :icon="mdiClose"
            variant="text"
            color="warning"
            size="small"
            aria-label="Close dialog"
            @click="importDialog = false"
          />
        </VCardTitle>
        <VCardText>
          <p class="mb-4 mt-n2 text-medium-emphasis">
            Download the
            <a
              class="text-decoration-none hover:text-decoration-underline"
              href="/templates/httpsms-contacts.csv"
              download
              >CSV template</a
            >, fill it in and upload it here. Separate multiple values within a
            cell using a semicolon (<code>;</code>).
          </p>
          <p class="mb-4 text-medium-emphasis text-body-2">
            Required columns: <code>Name</code>, <code>PhoneNumbers</code>.
            Optional: <code>Emails</code>, <code>BusinessName</code>,
            <code>Groups</code>, <code>Brands</code>, <code>Interests</code>,
            <code>Stage</code> (new, contacted, booked, customer,
            not_interested, stopped, lost), <code>Area</code> (valley, outside),
            <code>OptedOut</code> (yes/no), <code>OptOutReason</code>. Any other
            column is saved as a contact property. Up to 5,000 rows per file.
          </p>
          <p class="mb-4 text-medium-emphasis text-body-2">
            A row whose phone number already belongs to a contact
            <strong>updates</strong> that contact instead of creating a
            duplicate. Imports never undo an opt-out.
          </p>
          <VFileInput
            v-model="importFile"
            label="CSV file"
            color="primary"
            accept=".csv,text/csv"
            variant="outlined"
            density="comfortable"
            :prepend-icon="mdiFileUpload"
            hide-details="auto"
          />
          <VAlert
            v-if="importErrors.length"
            type="error"
            variant="tonal"
            density="comfortable"
            class="mt-4"
            :icon="mdiAlertCircleOutline"
          >
            <p class="font-weight-medium mb-1">We couldn't import your file:</p>
            <ul class="pl-4 mb-0">
              <li v-for="message in importErrors" :key="message">
                {{ message }}
              </li>
            </ul>
          </VAlert>
        </VCardText>
        <VCardActions class="pb-4">
          <VBtn
            color="primary"
            variant="flat"
            :prepend-icon="mdiFileUpload"
            :loading="saving"
            :disabled="saving || !importFile"
            @click="submitImport"
          >
            Import
          </VBtn>
          <v-spacer />
          <VBtn color="warning" variant="text" @click="importDialog = false">
            Close
          </VBtn>
        </VCardActions>
      </VCard>
    </VDialog>
  </VContainer>
</template>

<style scoped>
.sg-filter {
  flex: 1 1 160px;
  max-width: 240px;
}

.sg-group-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 20px;
  height: 20px;
  margin-left: 6px;
  padding: 0 6px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--sg-ink) 8%, transparent);
  color: inherit;
  font-size: 11px;
  font-weight: 800;
}

/* stylelint-disable-next-line selector-class-pattern -- shared BEM modifier from saubhagya.css */
.sg-chip--on .sg-group-count {
  background: color-mix(in srgb, var(--sg-on-ink) 22%, transparent);
}
</style>
