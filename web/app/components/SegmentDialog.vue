<script setup lang="ts">
import {
  mdiAccountMultipleCheckOutline,
  mdiAlertCircleOutline,
  mdiClose,
  mdiContentSaveCheck,
  mdiFilterVariant,
  mdiMessageOffOutline,
} from '@mdi/js'
import type {
  EntitiesContactFilter,
  EntitiesSegment,
} from '~~/shared/types/api'
import { useContactsStore } from '~/stores/contacts'
import { toApiError } from '~/utils/api-error'
import { CONTACT_AREAS, CONTACT_STAGES } from '~/utils/contact-audience'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    /** The segment to edit; null creates a new one. */
    segment?: EntitiesSegment | null
    /** Filter to start a new segment from (e.g. the contacts page filters). */
    initialFilter?: Partial<EntitiesContactFilter> | null
  }>(),
  { segment: null, initialFilter: null },
)

const emit = defineEmits<{
  saved: [segment: EntitiesSegment]
  'update:modelValue': [value: boolean]
}>()

const contactsStore = useContactsStore()

function emptyFilter(): EntitiesContactFilter {
  return {
    brands: [],
    interests: [],
    stages: [],
    areas: [],
    groups: [],
    consent: '',
  }
}

const name = ref('')
const description = ref('')
const filter = ref<EntitiesContactFilter>(emptyFilter())
const saving = ref(false)
const errors = ref<string[]>([])
const preview = ref<EntitiesSegment | null>(null)
const previewing = ref(false)
let previewTimer: ReturnType<typeof setTimeout> | undefined
let previewGeneration = 0

const brandOptions = computed(() =>
  (contactsStore.facets?.brands ?? []).map((item) => item.value),
)
const interestOptions = computed(() =>
  (contactsStore.facets?.interests ?? []).map((item) => item.value),
)
const groupOptions = computed(() =>
  contactsStore.groups.map((item) => item.name),
)
const stageOptions = CONTACT_STAGES.map(({ value, title }) => ({
  value,
  title,
}))
const areaOptions = CONTACT_AREAS.map(({ value, title }) => ({ value, title }))
const consentOptions = [
  { value: '', title: 'Everyone' },
  { value: 'subscribed', title: 'Only subscribed' },
  { value: 'opted_out', title: 'Only opted out' },
]

const dialogTitle = computed(() =>
  props.segment ? 'Edit Segment' : 'New Segment',
)

function reset() {
  errors.value = []
  preview.value = null
  if (props.segment) {
    name.value = props.segment.name
    description.value = props.segment.description ?? ''
    filter.value = { ...emptyFilter(), ...props.segment.filter }
  } else {
    name.value = ''
    description.value = ''
    filter.value = { ...emptyFilter(), ...(props.initialFilter ?? {}) }
  }
  schedulePreview(0)
}

function schedulePreview(delay = 300) {
  if (previewTimer) clearTimeout(previewTimer)
  previewTimer = setTimeout(async () => {
    const generation = ++previewGeneration
    previewing.value = true
    try {
      const result = await contactsStore.previewSegment(filter.value)
      if (generation === previewGeneration) preview.value = result
    } catch {
      if (generation === previewGeneration) preview.value = null
    } finally {
      if (generation === previewGeneration) previewing.value = false
    }
  }, delay)
}

watch(filter, () => schedulePreview(), { deep: true })

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      reset()
      if (!contactsStore.facets) {
        void contactsStore.loadFacets().catch(() => {})
      }
      if (!contactsStore.groups.length) {
        void contactsStore.loadGroups().catch(() => {})
      }
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  if (previewTimer) clearTimeout(previewTimer)
})

function close() {
  emit('update:modelValue', false)
}

async function save() {
  errors.value = []
  if (!name.value.trim()) {
    errors.value = ['The segment name is required.']
    return
  }
  saving.value = true
  try {
    const saved = await contactsStore.saveSegment(
      {
        name: name.value.trim(),
        description: description.value.trim(),
        filter: filter.value,
      },
      props.segment?.id,
    )
    emit('saved', saved)
    close()
  } catch (error: unknown) {
    const data = toApiError(error).data?.data
    errors.value =
      data && typeof data === 'object'
        ? Object.values(data as Record<string, string[]>).flat()
        : ['The segment could not be saved.']
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <VDialog
    :model-value="modelValue"
    max-width="640"
    opacity="0.9"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <VCard>
      <VCardTitle class="d-flex align-center">
        <span>{{ dialogTitle }}</span>
        <VSpacer />
        <VBtn
          :icon="mdiClose"
          variant="text"
          color="warning"
          size="small"
          aria-label="Close dialog"
          @click="close"
        />
      </VCardTitle>
      <VCardText>
        <p class="text-medium-emphasis mt-n2 mb-4">
          A segment is a saved filter. Its contacts are worked out every time
          you use it, so newly imported leads join automatically.
        </p>

        <VAlert
          v-if="errors.length"
          type="error"
          variant="tonal"
          density="comfortable"
          class="mb-4"
          :icon="mdiAlertCircleOutline"
        >
          <ul class="pl-4 mb-0">
            <li v-for="message in errors" :key="message">{{ message }}</li>
          </ul>
        </VAlert>

        <VTextField
          v-model="name"
          label="Name"
          placeholder="e.g Construction · Naksa Pass · Valley"
          variant="outlined"
          density="comfortable"
          persistent-placeholder
          counter="60"
          maxlength="60"
          class="mb-2"
        />
        <VTextField
          v-model="description"
          label="Description (optional)"
          placeholder="Who this is for and when to use it"
          variant="outlined"
          density="comfortable"
          persistent-placeholder
          maxlength="255"
          hide-details
          class="mb-4"
        />

        <div class="d-flex align-center text-subtitle-2 mb-2">
          <VIcon :icon="mdiFilterVariant" size="small" class="mr-1" />
          Who is in it
        </div>
        <p class="text-caption text-medium-emphasis mb-3">
          Contacts must match every box you fill in. Inside a box, any of the
          chosen values is enough. Leave a box empty to include everyone.
        </p>
        <VAutocomplete
          v-model="filter.brands"
          :items="brandOptions"
          label="Brands"
          variant="outlined"
          density="comfortable"
          multiple
          chips
          closable-chips
          clearable
          hide-details
          class="mb-3"
        />
        <VAutocomplete
          v-model="filter.interests"
          :items="interestOptions"
          label="Interests"
          variant="outlined"
          density="comfortable"
          multiple
          chips
          closable-chips
          clearable
          hide-details
          class="mb-3"
        />
        <VSelect
          v-model="filter.stages"
          :items="stageOptions"
          label="Stages"
          variant="outlined"
          density="comfortable"
          multiple
          chips
          closable-chips
          clearable
          hide-details
          class="mb-3"
        />
        <div class="d-flex ga-3 mb-3">
          <VSelect
            v-model="filter.areas"
            :items="areaOptions"
            label="Areas"
            variant="outlined"
            density="comfortable"
            multiple
            chips
            closable-chips
            clearable
            hide-details
          />
          <VSelect
            v-model="filter.consent"
            :items="consentOptions"
            label="SMS consent"
            variant="outlined"
            density="comfortable"
            hide-details
          />
        </div>
        <VAutocomplete
          v-if="groupOptions.length"
          v-model="filter.groups"
          :items="groupOptions"
          label="Groups"
          variant="outlined"
          density="comfortable"
          multiple
          chips
          closable-chips
          clearable
          hide-details
          class="mb-3"
        />

        <VSheet
          rounded="lg"
          class="sg-segment-preview d-flex align-center ga-3 pa-3 mt-2"
        >
          <VIcon :icon="mdiAccountMultipleCheckOutline" color="primary" />
          <div v-if="preview" class="text-body-2">
            <strong>{{ preview.count.toLocaleString() }}</strong>
            {{ preview.count === 1 ? 'contact' : 'contacts' }} right now ·
            <strong>{{ preview.sendable_count.toLocaleString() }}</strong> can
            receive SMS
            <span
              v-if="preview.count > preview.sendable_count"
              class="text-medium-emphasis"
            >
              <VIcon :icon="mdiMessageOffOutline" size="14" class="ml-1" />
              {{ (preview.count - preview.sendable_count).toLocaleString() }}
              opted out
            </span>
          </div>
          <span v-else class="text-body-2 text-medium-emphasis">
            Counting contacts…
          </span>
          <VSpacer />
          <VProgressCircular
            v-if="previewing"
            indeterminate
            size="18"
            width="2"
            color="primary"
          />
        </VSheet>
      </VCardText>
      <VCardActions class="pb-4">
        <VBtn
          color="primary"
          variant="flat"
          :loading="saving"
          :disabled="saving"
          :prepend-icon="mdiContentSaveCheck"
          @click="save"
        >
          Save Segment
        </VBtn>
        <VSpacer />
        <VBtn color="warning" variant="text" @click="close">Close</VBtn>
      </VCardActions>
    </VCard>
  </VDialog>
</template>

<style scoped>
.sg-segment-preview {
  background: color-mix(in srgb, var(--sg-ink) 5%, transparent);
}
</style>
