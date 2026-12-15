import { defineStore } from 'pinia'
import { ref } from 'vue'
import type {
  EntitiesBrandSignature,
  EntitiesTemplate,
} from '~~/shared/types/api'
import { getApiErrorMessage } from '~/utils/api-error'

export interface TemplateInput {
  name: string
  brand: string
  kind: string
  language: string
  content: string
  add_signature: boolean
}

export const useTemplatesStore = defineStore('templates', () => {
  const templates = ref<EntitiesTemplate[]>([])
  const signatures = ref<EntitiesBrandSignature[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const { apiFetch } = useApi()
  const notificationsStore = useNotificationsStore()

  async function loadTemplates(): Promise<void> {
    loading.value = true
    try {
      const [templateResponse, signatureResponse] = await Promise.all([
        apiFetch<{ data: EntitiesTemplate[] }>('/v1/templates'),
        apiFetch<{ data: EntitiesBrandSignature[] }>(
          '/v1/templates/signatures',
        ),
      ])
      templates.value = templateResponse.data ?? []
      signatures.value = signatureResponse.data ?? []
      loaded.value = true
    } catch (error: unknown) {
      notificationsStore.addNotification({
        message: getApiErrorMessage(error, 'Error while loading templates'),
        type: 'error',
      })
      throw error
    } finally {
      loading.value = false
    }
  }

  async function saveTemplate(
    input: TemplateInput,
    id?: string,
  ): Promise<EntitiesTemplate> {
    const response = await apiFetch<{ data: EntitiesTemplate }>(
      id ? `/v1/templates/${id}` : '/v1/templates',
      { method: id ? 'PUT' : 'POST', body: input },
    )
    const saved = response.data
    const others = templates.value.filter((item) => item.id !== saved.id)
    templates.value = [...others, saved].sort((a, b) =>
      a.name.localeCompare(b.name, undefined, { sensitivity: 'base' }),
    )
    notificationsStore.addNotification({
      message: id ? 'Template updated' : 'Template saved',
      type: 'success',
    })
    return saved
  }

  async function deleteTemplate(id: string): Promise<void> {
    try {
      await apiFetch(`/v1/templates/${id}`, { method: 'DELETE' })
    } catch (error: unknown) {
      notificationsStore.addNotification({
        message: getApiErrorMessage(error, 'Error while deleting template'),
        type: 'error',
      })
      throw error
    }
    templates.value = templates.value.filter((item) => item.id !== id)
    notificationsStore.addNotification({
      message: 'Template deleted',
      type: 'success',
    })
  }

  async function saveSignatures(
    values: { brand: string; signature: string }[],
  ): Promise<void> {
    const response = await apiFetch<{ data: EntitiesBrandSignature[] }>(
      '/v1/templates/signatures',
      { method: 'PUT', body: { signatures: values } },
    )
    signatures.value = response.data ?? []
    notificationsStore.addNotification({
      message: 'Brand signatures saved',
      type: 'success',
    })
  }

  function signatureFor(brand: string): string {
    return (
      signatures.value.find((item) => item.brand === brand)?.signature ?? ''
    )
  }

  function resetState() {
    templates.value = []
    signatures.value = []
    loading.value = false
    loaded.value = false
  }

  return {
    templates,
    signatures,
    loading,
    loaded,
    loadTemplates,
    saveTemplate,
    deleteTemplate,
    saveSignatures,
    signatureFor,
    resetState,
  }
})
