<script setup lang="ts">
import {
  mdiArrowLeft,
  mdiContentCopy,
  mdiContentSaveOutline,
  mdiDotsVertical,
  mdiPencilOutline,
  mdiPlus,
  mdiSend,
  mdiSignatureFreehand,
  mdiTextBoxMultipleOutline,
  mdiTrashCanOutline,
} from '@mdi/js'
import type { EntitiesTemplate } from '~~/shared/types/api'
import { useContactsStore } from '~/stores/contacts'
import { useTemplatesStore } from '~/stores/templates'
import { getApiErrorMessage } from '~/utils/api-error'
import {
  TEMPLATE_KINDS,
  composeTemplate,
  smsLength,
  templateKindTitle,
  templateLanguageTitle,
} from '~/utils/sms-template'

definePageMeta({
  middleware: ['auth'],
})

useHead({
  title: 'Templates - Saubhagya SMS',
})

const templatesStore = useTemplatesStore()
const contactsStore = useContactsStore()
const notificationsStore = useNotificationsStore()

const dialog = ref(false)
const editing = ref<EntitiesTemplate | null>(null)
const copyFrom = ref<Partial<EntitiesTemplate> | null>(null)
const deleteDialog = ref(false)
const deleting = ref<EntitiesTemplate | null>(null)
const deletingBusy = ref(false)
const search = ref('')
const kindFilter = ref<string | null>(null)
const brandFilter = ref<string | null>(null)

const signatureDrafts = ref<Record<string, string>>({})
const newSignatureBrand = ref('')
const savingSignatures = ref(false)

const brands = computed(() => {
  const values = new Set<string>()
  for (const item of contactsStore.facets?.brands ?? []) values.add(item.value)
  for (const item of templatesStore.signatures) values.add(item.brand)
  for (const item of templatesStore.templates) {
    if (item.brand) values.add(item.brand)
  }
  for (const brand of Object.keys(signatureDrafts.value)) values.add(brand)
  return [...values].sort((a, b) => a.localeCompare(b))
})

const signaturesChanged = computed(() =>
  brands.value.some(
    (brand) =>
      (signatureDrafts.value[brand] ?? '').trim() !==
      templatesStore.signatureFor(brand).trim(),
  ),
)

const filtered = computed(() => {
  const term = search.value.trim().toLowerCase()
  return templatesStore.templates.filter((template) => {
    if (kindFilter.value && template.kind !== kindFilter.value) return false
    if (brandFilter.value && template.brand !== brandFilter.value) return false
    if (!term) return true
    return (
      template.name.toLowerCase().includes(term) ||
      template.content.toLowerCase().includes(term)
    )
  })
})

const kindOptions = TEMPLATE_KINDS.map(({ value, title }) => ({
  value,
  title,
}))

function resetSignatureDrafts() {
  const drafts: Record<string, string> = {}
  for (const item of templatesStore.signatures) {
    drafts[item.brand] = item.signature
  }
  signatureDrafts.value = drafts
}

onMounted(async () => {
  await Promise.all([
    templatesStore.loadTemplates().catch(() => {}),
    contactsStore.loadFacets().catch(() => {}),
  ])
  resetSignatureDrafts()
})

function partsFor(template: EntitiesTemplate) {
  return smsLength(composeTemplate(template, templatesStore.signatures))
}

function openNew() {
  editing.value = null
  copyFrom.value = null
  dialog.value = true
}

function openEdit(template: EntitiesTemplate) {
  editing.value = template
  copyFrom.value = null
  dialog.value = true
}

function openCopy(template: EntitiesTemplate) {
  editing.value = null
  copyFrom.value = { ...template, name: `${template.name} (copy)` }
  dialog.value = true
}

function openDelete(template: EntitiesTemplate) {
  deleting.value = template
  deleteDialog.value = true
}

async function confirmDelete() {
  if (!deleting.value) return
  deletingBusy.value = true
  try {
    await templatesStore.deleteTemplate(deleting.value.id)
    deleteDialog.value = false
  } catch {
    // The store shows the error.
  } finally {
    deletingBusy.value = false
  }
}

function addSignatureBrand() {
  const brand = (newSignatureBrand.value ?? '').trim()
  if (!brand) return
  if (!(brand in signatureDrafts.value)) {
    signatureDrafts.value = { ...signatureDrafts.value, [brand]: '' }
  }
  newSignatureBrand.value = ''
}

async function saveSignatures() {
  savingSignatures.value = true
  try {
    await templatesStore.saveSignatures(
      brands.value
        .map((brand) => ({
          brand,
          signature: (signatureDrafts.value[brand] ?? '').trim(),
        }))
        .filter((item) => item.signature),
    )
    resetSignatureDrafts()
  } catch (error: unknown) {
    notificationsStore.addNotification({
      message: getApiErrorMessage(error, 'Error while saving signatures'),
      type: 'error',
    })
  } finally {
    savingSignatures.value = false
  }
}
</script>

<template>
  <VContainer fluid class="px-0 pt-0">
    <VAppBar>
      <VBtn icon to="/bulk-messages" aria-label="Back to bulk send">
        <VIcon :icon="mdiArrowLeft" />
      </VBtn>
      <VToolbarTitle>Templates</VToolbarTitle>
      <VProgressLinear
        :active="templatesStore.loading"
        :indeterminate="templatesStore.loading"
        color="primary"
        location="bottom"
        absolute
      />
    </VAppBar>

    <VContainer class="pt-0">
      <VRow>
        <VCol cols="12">
          <div class="d-flex align-center">
            <h1 class="text-display-large mb-1">Templates</h1>
            <VSpacer />
            <VBtn
              class="ml-4 mt-12 mb-4"
              color="primary"
              variant="flat"
              :prepend-icon="mdiPlus"
              @click="openNew"
            >
              New Template
            </VBtn>
          </div>
          <p class="text-medium-emphasis mb-6">
            Write each message once and reuse it. Variables such as
            <code>{first_name|Hajur}</code> are filled in for every contact when
            you send, and each brand's signature is added at the end. Pick a
            template on the Bulk send page.
          </p>

          <div class="d-flex flex-wrap ga-3 mb-4">
            <VTextField
              v-model="search"
              label="Search templates"
              variant="outlined"
              density="compact"
              clearable
              hide-details
              class="sg-templates-search"
            />
            <VSelect
              v-model="kindFilter"
              :items="kindOptions"
              label="Type"
              variant="outlined"
              density="compact"
              clearable
              hide-details
              class="sg-templates-filter"
            />
            <VSelect
              v-model="brandFilter"
              :items="brands"
              label="Brand"
              variant="outlined"
              density="compact"
              clearable
              hide-details
              class="sg-templates-filter"
            />
          </div>

          <VSheet
            v-if="
              templatesStore.loaded && templatesStore.templates.length === 0
            "
            rounded="lg"
            class="sg-templates-empty pa-8 text-center mb-6"
          >
            <VIcon
              :icon="mdiTextBoxMultipleOutline"
              size="40"
              class="mb-2 text-medium-emphasis"
            />
            <p class="text-body-1 mb-4">No templates yet.</p>
            <VBtn
              color="primary"
              variant="tonal"
              :prepend-icon="mdiPlus"
              @click="openNew"
            >
              Write your first template
            </VBtn>
          </VSheet>
          <p
            v-else-if="templatesStore.loaded && filtered.length === 0"
            class="text-medium-emphasis mb-6"
          >
            No templates match these filters.
          </p>

          <VRow class="mb-6">
            <VCol
              v-for="template in filtered"
              :key="template.id"
              cols="12"
              md="6"
            >
              <VCard
                variant="outlined"
                rounded="lg"
                class="h-100 d-flex flex-column"
              >
                <VCardTitle class="d-flex align-center pb-1">
                  <span class="text-truncate">{{ template.name }}</span>
                  <VSpacer />
                  <VMenu>
                    <template #activator="{ props: menu }">
                      <VBtn
                        v-bind="menu"
                        :icon="mdiDotsVertical"
                        variant="text"
                        size="small"
                        :aria-label="`Actions for ${template.name}`"
                      />
                    </template>
                    <VList density="compact">
                      <VListItem
                        :prepend-icon="mdiPencilOutline"
                        title="Edit"
                        @click="openEdit(template)"
                      />
                      <VListItem
                        :prepend-icon="mdiContentCopy"
                        title="Make a copy"
                        @click="openCopy(template)"
                      />
                      <VListItem
                        :prepend-icon="mdiTrashCanOutline"
                        title="Delete"
                        base-color="error"
                        @click="openDelete(template)"
                      />
                    </VList>
                  </VMenu>
                </VCardTitle>
                <div class="d-flex flex-wrap ga-2 px-4 pb-2">
                  <VChip size="small" variant="tonal" color="primary">
                    {{ templateKindTitle(template.kind) }}
                  </VChip>
                  <VChip size="small" variant="tonal">
                    {{ templateLanguageTitle(template.language) }}
                  </VChip>
                  <VChip v-if="template.brand" size="small" variant="outlined">
                    {{ template.brand }}
                  </VChip>
                </div>
                <VCardText class="sg-template-text text-body-2 flex-grow-1">
                  {{ composeTemplate(template, templatesStore.signatures) }}
                </VCardText>
                <VCardActions class="px-4 pb-3">
                  <span class="text-caption text-medium-emphasis">
                    about {{ partsFor(template).parts }}
                    {{
                      partsFor(template).parts === 1 ? 'SMS part' : 'SMS parts'
                    }}
                    before names are filled in
                  </span>
                  <VSpacer />
                  <VBtn
                    variant="tonal"
                    color="primary"
                    size="small"
                    :prepend-icon="mdiSend"
                    :to="{
                      path: '/bulk-messages',
                      query: { template: template.id },
                    }"
                  >
                    Use
                  </VBtn>
                </VCardActions>
              </VCard>
            </VCol>
          </VRow>

          <VCard variant="outlined" rounded="lg" class="mb-8">
            <VCardTitle class="d-flex align-center">
              <VIcon :icon="mdiSignatureFreehand" class="mr-2" />
              Brand signatures
            </VCardTitle>
            <VCardText>
              <p class="text-medium-emphasis mb-4">
                Added on its own line at the end of each template for that
                brand, so every SMS says who it is from. Keep it short: it
                counts toward the SMS length.
              </p>
              <VTextField
                v-for="brand in brands"
                :key="brand"
                v-model="signatureDrafts[brand]"
                :label="brand"
                placeholder="- Brand name, phone number"
                persistent-placeholder
                variant="outlined"
                density="comfortable"
                maxlength="120"
                counter="120"
                class="mb-2"
              />
              <div class="d-flex ga-2 align-center">
                <VTextField
                  v-model="newSignatureBrand"
                  label="Another brand"
                  variant="outlined"
                  density="compact"
                  hide-details
                  class="sg-templates-filter"
                  @keydown.enter.prevent="addSignatureBrand"
                />
                <VBtn
                  variant="text"
                  :prepend-icon="mdiPlus"
                  :disabled="!newSignatureBrand?.trim()"
                  @click="addSignatureBrand"
                >
                  Add
                </VBtn>
              </div>
            </VCardText>
            <VCardActions class="px-4 pb-4">
              <VBtn
                color="primary"
                variant="flat"
                :prepend-icon="mdiContentSaveOutline"
                :loading="savingSignatures"
                :disabled="!signaturesChanged || savingSignatures"
                @click="saveSignatures"
              >
                Save Signatures
              </VBtn>
            </VCardActions>
          </VCard>
        </VCol>
      </VRow>
    </VContainer>

    <TemplateDialog v-model="dialog" :template="editing" :initial="copyFrom" />

    <VDialog v-model="deleteDialog" max-width="480">
      <VCard>
        <VCardTitle>Delete template?</VCardTitle>
        <VCardText>
          <strong>{{ deleting?.name }}</strong> will be deleted. Messages
          already sent with it are kept.
        </VCardText>
        <VCardActions>
          <VBtn
            color="error"
            variant="flat"
            :loading="deletingBusy"
            @click="confirmDelete"
          >
            Delete
          </VBtn>
          <VSpacer />
          <VBtn variant="text" @click="deleteDialog = false">Cancel</VBtn>
        </VCardActions>
      </VCard>
    </VDialog>
  </VContainer>
</template>

<style scoped>
.sg-templates-search {
  flex: 1 1 260px;
}

.sg-templates-filter {
  flex: 0 1 220px;
  min-width: 180px;
}

.sg-templates-empty {
  background: color-mix(in srgb, var(--sg-ink) 4%, transparent);
}

.sg-template-text {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
