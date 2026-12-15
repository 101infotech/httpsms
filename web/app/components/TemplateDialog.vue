<script setup lang="ts">
import {
  mdiAlertCircleOutline,
  mdiClose,
  mdiCodeBraces,
  mdiContentSaveCheck,
  mdiEyeOutline,
  mdiSignatureFreehand,
} from '@mdi/js'
import type { EntitiesContact, EntitiesTemplate } from '~~/shared/types/api'
import { useContactsStore } from '~/stores/contacts'
import { useTemplatesStore } from '~/stores/templates'
import { toApiError } from '~/utils/api-error'
import {
  MAX_TEMPLATE_CONTENT_LENGTH,
  TEMPLATE_KINDS,
  TEMPLATE_LANGUAGES,
  TEMPLATE_VARIABLES,
  composeTemplate,
  renderTemplate,
  smsLength,
  templateDataFor,
  unknownTemplateVariables,
} from '~/utils/sms-template'

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    /** The template to edit; null creates a new one. */
    template?: EntitiesTemplate | null
    /** Values to start a new template from, e.g. a copy of another. */
    initial?: Partial<EntitiesTemplate> | null
  }>(),
  { template: null, initial: null },
)

const emit = defineEmits<{
  saved: [template: EntitiesTemplate]
  'update:modelValue': [value: boolean]
}>()

const contactsStore = useContactsStore()
const templatesStore = useTemplatesStore()
const { apiFetch } = useApi()

const name = ref('')
const brand = ref('')
const kind = ref('sales')
const language = ref('ne')
const content = ref('')
const addSignature = ref(true)
const saving = ref(false)
const errors = ref<string[]>([])
const editor = ref<{ $el: HTMLElement } | null>(null)

// Preview contact: null previews a number that is not a saved contact.
const sampleContact = ref<EntitiesContact | null>(null)
const sampleSearch = ref('')
const sampleResults = ref<EntitiesContact[]>([])
const searchingSamples = ref(false)
let sampleTimer: ReturnType<typeof setTimeout> | undefined

const brandOptions = computed(() => {
  const values = new Set<string>()
  for (const item of contactsStore.facets?.brands ?? []) values.add(item.value)
  for (const item of templatesStore.signatures) values.add(item.brand)
  for (const item of templatesStore.templates) {
    if (item.brand) values.add(item.brand)
  }
  return [...values].sort((a, b) => a.localeCompare(b))
})

const kindOptions = TEMPLATE_KINDS.map(({ value, title, hint }) => ({
  value,
  title,
  props: { subtitle: hint },
}))
const languageOptions = TEMPLATE_LANGUAGES.map(({ value, title }) => ({
  value,
  title,
}))
const kindHint = computed(
  () => TEMPLATE_KINDS.find((item) => item.value === kind.value)?.hint ?? '',
)

const signature = computed(() => templatesStore.signatureFor(brand.value))
const composed = computed(() =>
  composeTemplate(
    {
      content: content.value.trim(),
      add_signature: addSignature.value,
      brand: brand.value,
    },
    templatesStore.signatures,
  ),
)
const rendered = computed(() =>
  renderTemplate(
    composed.value,
    templateDataFor(sampleContact.value, brand.value, language.value),
  ),
)
const length = computed(() => smsLength(rendered.value))
const unknown = computed(() => unknownTemplateVariables(content.value))

const sampleItems = computed(() => {
  const items = [...sampleResults.value]
  if (
    sampleContact.value &&
    !items.some((item) => item.id === sampleContact.value?.id)
  ) {
    items.unshift(sampleContact.value)
  }
  return items
})

const dialogTitle = computed(() =>
  props.template ? 'Edit Template' : 'New Template',
)

function reset() {
  errors.value = []
  const source = props.template ?? props.initial ?? {}
  name.value = source.name ?? ''
  brand.value = source.brand ?? ''
  kind.value = source.kind ?? 'sales'
  language.value = source.language ?? 'ne'
  content.value = source.content ?? ''
  addSignature.value = source.add_signature ?? true
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    reset()
    if (!contactsStore.facets) {
      void contactsStore.loadFacets().catch(() => {})
    }
    void searchSamples('')
  },
  { immediate: true },
)

watch(sampleSearch, (term) => {
  if (sampleTimer) clearTimeout(sampleTimer)
  sampleTimer = setTimeout(() => void searchSamples(term ?? ''), 300)
})

onBeforeUnmount(() => {
  if (sampleTimer) clearTimeout(sampleTimer)
})

async function searchSamples(term: string) {
  searchingSamples.value = true
  try {
    const params: Record<string, string | number> = { limit: 10 }
    if (term.trim()) params.query = term.trim()
    if (!term.trim() && brand.value) params.brand = brand.value
    const response = await apiFetch<{ data: EntitiesContact[] }>(
      '/v1/contacts',
      { params },
    )
    sampleResults.value = response.data ?? []
  } catch {
    sampleResults.value = []
  } finally {
    searchingSamples.value = false
  }
}

function sampleTitle(contact: EntitiesContact): string {
  const number = contact.phone_numbers?.[0] ?? ''
  return contact.name ? `${contact.name} · ${number}` : number
}

function insertVariable(example: string) {
  const textarea = editor.value?.$el.querySelector('textarea')
  if (!textarea) {
    content.value += example
    return
  }
  const start = textarea.selectionStart ?? content.value.length
  const end = textarea.selectionEnd ?? start
  content.value =
    content.value.slice(0, start) + example + content.value.slice(end)
  nextTick(() => {
    textarea.focus()
    const cursor = start + example.length
    textarea.setSelectionRange(cursor, cursor)
  })
}

function close() {
  emit('update:modelValue', false)
}

async function save() {
  errors.value = []
  if (!name.value.trim()) errors.value.push('The template name is required.')
  if (!content.value.trim()) errors.value.push('The message text is required.')
  if (unknown.value.length) {
    errors.value.push(
      `Unknown variable {${unknown.value.join('}, {')}}. Pick one from the list above the text.`,
    )
  }
  if (errors.value.length) return

  saving.value = true
  try {
    const saved = await templatesStore.saveTemplate(
      {
        name: name.value.trim(),
        brand: (brand.value ?? '').trim(),
        kind: kind.value,
        language: language.value,
        content: content.value.trim(),
        add_signature: addSignature.value,
      },
      props.template?.id,
    )
    emit('saved', saved)
    close()
  } catch (error: unknown) {
    const data = toApiError(error).data?.data
    errors.value =
      data && typeof data === 'object'
        ? Object.values(data as Record<string, string[]>).flat()
        : ['The template could not be saved.']
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <VDialog
    :model-value="modelValue"
    max-width="760"
    opacity="0.9"
    scrollable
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
          placeholder="e.g Naksa Pass offer · December"
          variant="outlined"
          density="comfortable"
          persistent-placeholder
          counter="60"
          maxlength="60"
          class="mb-2"
        />
        <VRow dense>
          <VCol cols="12" md="5">
            <VCombobox
              v-model="brand"
              :items="brandOptions"
              label="Brand"
              placeholder="No brand"
              persistent-placeholder
              variant="outlined"
              density="comfortable"
              clearable
              hide-details
            />
          </VCol>
          <VCol cols="7" md="4">
            <VSelect
              v-model="kind"
              :items="kindOptions"
              label="Type"
              variant="outlined"
              density="comfortable"
              hide-details
            />
          </VCol>
          <VCol cols="5" md="3">
            <VSelect
              v-model="language"
              :items="languageOptions"
              label="Language"
              variant="outlined"
              density="comfortable"
              hide-details
            />
          </VCol>
        </VRow>
        <p class="text-caption text-medium-emphasis mt-1 mb-4">
          {{ kindHint }}.
        </p>

        <div class="d-flex align-center text-subtitle-2 mb-2">
          <VIcon :icon="mdiCodeBraces" size="small" class="mr-1" />
          Insert a variable
        </div>
        <div class="d-flex flex-wrap ga-2 mb-2">
          <VChip
            v-for="variable in TEMPLATE_VARIABLES"
            :key="variable.name"
            size="small"
            variant="tonal"
            color="primary"
            @click="insertVariable(variable.example)"
          >
            {{ variable.title }}
          </VChip>
        </div>
        <p class="text-caption text-medium-emphasis mb-3">
          Text after <code>|</code> is used when a contact has no value, so
          <code>{name|Hajur}</code> greets unknown numbers as “Hajur”.
        </p>
        <VTextarea
          ref="editor"
          v-model="content"
          label="Message"
          placeholder="Namaste {first_name|Hajur}, …"
          persistent-placeholder
          variant="outlined"
          rows="5"
          auto-grow
          :counter="MAX_TEMPLATE_CONTENT_LENGTH"
          :maxlength="MAX_TEMPLATE_CONTENT_LENGTH"
        />

        <VSwitch
          v-model="addSignature"
          color="primary"
          density="compact"
          hide-details
          inset
          class="mb-1"
        >
          <template #label>
            <span class="d-flex align-center">
              <VIcon :icon="mdiSignatureFreehand" size="small" class="mr-1" />
              Add the brand signature
            </span>
          </template>
        </VSwitch>
        <p
          v-if="addSignature && !signature"
          class="text-caption text-medium-emphasis mb-3"
        >
          {{
            brand
              ? `${brand} has no signature yet. Add one under Brand signatures on the Templates page.`
              : 'Pick a brand to add its signature.'
          }}
        </p>

        <VSheet rounded="lg" class="sg-template-preview pa-3 mt-3">
          <div class="d-flex align-center flex-wrap ga-2 mb-2">
            <VIcon :icon="mdiEyeOutline" size="small" />
            <span class="text-subtitle-2">Preview for</span>
            <VAutocomplete
              v-model="sampleContact"
              v-model:search="sampleSearch"
              :items="sampleItems"
              :item-title="sampleTitle"
              :loading="searchingSamples"
              return-object
              no-filter
              clearable
              placeholder="A number that is not a contact"
              persistent-placeholder
              variant="outlined"
              density="compact"
              hide-details
              class="sg-template-sample"
            />
          </div>
          <div class="sg-template-bubble text-body-2">
            {{ rendered || 'Your message will appear here.' }}
          </div>
          <div
            class="d-flex flex-wrap ga-3 text-caption text-medium-emphasis mt-2"
          >
            <span
              ><strong>{{ length.length }}</strong> characters</span
            >
            <span
              ><strong>{{ length.parts }}</strong>
              {{ length.parts === 1 ? 'SMS part' : 'SMS parts' }}</span
            >
            <span>
              {{
                length.encoding === 'UCS-2'
                  ? `Nepali/Unicode: ${length.perPart} characters per part`
                  : `Plain text: ${length.perPart} characters per part`
              }}
            </span>
          </div>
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
          Save Template
        </VBtn>
        <VSpacer />
        <VBtn color="warning" variant="text" @click="close">Close</VBtn>
      </VCardActions>
    </VCard>
  </VDialog>
</template>

<style scoped>
.sg-template-preview {
  background: color-mix(in srgb, var(--sg-ink) 5%, transparent);
}

.sg-template-sample {
  flex: 1 1 260px;
  min-width: 220px;
}

.sg-template-bubble {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  border-radius: 16px 16px 16px 4px;
  padding: 10px 14px;
  background: color-mix(in srgb, var(--sg-ink) 8%, transparent);
}
</style>
