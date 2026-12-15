import { defineStore } from 'pinia'
import { ref } from 'vue'
import type {
  EntitiesContact,
  EntitiesContactFacets,
  EntitiesContactFilter,
  EntitiesContactGroup,
  EntitiesSegment,
} from '~~/shared/types/api'
import { getApiErrorMessage } from '~/utils/api-error'
import {
  emptyContactFilters,
  type ContactFilters,
} from '~/utils/contact-audience'

export interface ContactInput {
  name: string
  business_name?: string
  emails: string[]
  phone_numbers: string[]
  groups: string[]
  brands?: string[]
  interests?: string[]
  stage?: string
  area?: string
  opted_out?: boolean
  opt_out_reason?: string
  properties?: Record<string, string>
}

export interface LoadContactsOptions {
  force?: boolean
  skip?: number
  limit?: number
  sortBy?: 'name' | 'updated_at'
  sortDescending?: boolean
  group?: string | null
  filters?: ContactFilters
  segment?: string | null
}

export interface SegmentInput {
  name: string
  description: string
  filter: EntitiesContactFilter
}

export interface ContactMutationOptions {
  refresh?: boolean
}

// DEFAULT_LIMIT mirrors the contacts page's initial items-per-page. It is only
// used when a caller (e.g. a mutation refresh) does not specify its own limit.
const DEFAULT_LIMIT = 10

export const useContactsStore = defineStore('contacts', () => {
  const contacts = ref<EntitiesContact[]>([])
  const groups = ref<EntitiesContactGroup[]>([])
  const group = ref<string | null>(null)
  const filters = ref<ContactFilters>(emptyContactFilters())
  const facets = ref<EntitiesContactFacets | null>(null)
  const segments = ref<EntitiesSegment[]>([])
  const segment = ref<string | null>(null)
  const total = ref(0)
  const loading = ref(false)
  const search = ref('')
  const { apiFetch } = useApi()
  const notificationsStore = useNotificationsStore()
  let loadContactsGeneration = 0

  // The pagination window last requested by the page. Mutation-triggered
  // refreshes reuse it so the user stays on the page they were viewing.
  let currentSkip = 0
  let currentLimit = DEFAULT_LIMIT
  let currentSortBy: 'name' | 'updated_at' = 'updated_at'
  let currentSortDescending = true
  let currentGroup: string | null = null
  let currentFilters: ContactFilters = emptyContactFilters()
  let currentSegment: string | null = null

  function normalizeOptions(
    options: LoadContactsOptions | boolean,
  ): LoadContactsOptions {
    if (typeof options === 'boolean') {
      return { force: options }
    }
    return options
  }

  async function loadContacts(
    options: LoadContactsOptions | boolean = {},
  ): Promise<void> {
    const {
      force = false,
      skip,
      limit,
      sortBy,
      sortDescending,
      group: selectedGroup,
      filters: selectedFilters,
      segment: selectedSegment,
    } = normalizeOptions(options)

    if (skip !== undefined) {
      currentSkip = skip
    }
    if (limit !== undefined) {
      currentLimit = limit
    }
    if (sortBy !== undefined) {
      currentSortBy = sortBy
    }
    if (sortDescending !== undefined) {
      currentSortDescending = sortDescending
    }

    let groupChanged = false
    if (selectedGroup !== undefined) {
      const nextGroup = selectedGroup?.trim() || null
      groupChanged = nextGroup !== currentGroup
      currentGroup = nextGroup
      group.value = nextGroup
    }

    let filtersChanged = false
    if (selectedFilters !== undefined) {
      filtersChanged =
        JSON.stringify(selectedFilters) !== JSON.stringify(currentFilters)
      currentFilters = { ...selectedFilters }
      filters.value = { ...selectedFilters }
    }

    let segmentChanged = false
    if (selectedSegment !== undefined) {
      segmentChanged = selectedSegment !== currentSegment
      currentSegment = selectedSegment
      segment.value = selectedSegment
    }

    if (
      contacts.value.length > 0 &&
      !force &&
      !groupChanged &&
      !filtersChanged &&
      !segmentChanged
    )
      return

    const generation = ++loadContactsGeneration
    loading.value = true
    try {
      const term = search.value.trim()
      const params: Record<string, string | number | boolean> = {
        skip: currentSkip,
        limit: currentLimit,
        sort_by: currentSortBy,
        sort_descending: currentSortDescending,
      }
      if (term) {
        params.query = term
      }
      if (currentGroup) {
        params.group = currentGroup
      }
      if (currentSegment) {
        params.segment = currentSegment
      }
      for (const [key, value] of Object.entries(currentFilters)) {
        if (value) {
          params[key] = value
        }
      }
      const response = await apiFetch<{
        data: EntitiesContact[]
        total?: number
      }>('/v1/contacts', { params })
      if (generation === loadContactsGeneration) {
        contacts.value = response.data ?? []
        total.value = response.total ?? contacts.value.length
      }
    } catch (error: unknown) {
      if (generation !== loadContactsGeneration) {
        return
      }
      notificationsStore.addNotification({
        message: getApiErrorMessage(error, 'Error while loading contacts'),
        type: 'error',
      })
      throw error
    } finally {
      if (generation === loadContactsGeneration) {
        loading.value = false
      }
    }
  }

  async function saveContacts(
    items: ContactInput | ContactInput[],
    options: ContactMutationOptions = {},
  ): Promise<EntitiesContact[]> {
    const contactsToSave = Array.isArray(items) ? items : [items]
    const { refresh = true } = options

    loading.value = true
    try {
      let response: { data: EntitiesContact[] }
      try {
        response = await apiFetch<{ data: EntitiesContact[] }>('/v1/contacts', {
          method: 'POST',
          body: contactsToSave,
        })
      } catch (error: unknown) {
        notificationsStore.addNotification({
          message: getApiErrorMessage(error, 'Error while saving contacts'),
          type: 'error',
        })
        throw error
      }

      notificationsStore.addNotification({
        message:
          contactsToSave.length > 1
            ? 'Contacts created successfully'
            : 'Contact created successfully',
        type: 'success',
      })
      if (refresh) {
        await loadContacts(true)
        void loadFacets().catch(() => {})
      }
      return response.data
    } finally {
      loading.value = false
    }
  }

  async function updateContact(
    id: string,
    payload: ContactInput,
    options: ContactMutationOptions = {},
  ): Promise<EntitiesContact> {
    const { refresh = true } = options
    loading.value = true
    try {
      let response: { data: EntitiesContact }
      try {
        response = await apiFetch<{ data: EntitiesContact }>(
          `/v1/contacts/${id}`,
          {
            method: 'PUT',
            body: payload,
          },
        )
      } catch (error: unknown) {
        notificationsStore.addNotification({
          message: getApiErrorMessage(error, 'Error while updating contact'),
          type: 'error',
        })
        throw error
      }

      notificationsStore.addNotification({
        message: 'Contact updated',
        type: 'success',
      })
      if (refresh) {
        await loadContacts(true)
        void loadFacets().catch(() => {})
      }
      return response.data
    } finally {
      loading.value = false
    }
  }

  async function deleteContact(id: string): Promise<void> {
    loading.value = true
    try {
      await apiFetch(`/v1/contacts/${id}`, { method: 'DELETE' })
      // Invalidate any in-flight load so a stale response cannot resurrect the
      // just-deleted contact. Bumping the generation makes loadContacts skip
      // its assignment (and its finally toggling loading) for the older request.
      loadContactsGeneration++
      contacts.value = contacts.value.filter((contact) => contact.id !== id)
      total.value = Math.max(0, total.value - 1)
      void loadFacets().catch(() => {})
      notificationsStore.addNotification({
        message: 'Contact deleted successfully',
        type: 'success',
      })
    } catch (error: unknown) {
      notificationsStore.addNotification({
        message: getApiErrorMessage(error, 'Error while deleting contact'),
        type: 'error',
      })
      throw error
    } finally {
      loading.value = false
    }
  }

  async function uploadCsv(file: File): Promise<void> {
    loading.value = true
    let message = 'Contacts imported successfully'
    try {
      try {
        const formData = new FormData()
        formData.append('document', file)

        const response = await apiFetch<{ message?: string }>(
          '/v1/contacts/upload',
          {
            method: 'POST',
            body: formData,
          },
        )
        message = response?.message
          ? response.message.charAt(0).toUpperCase() + response.message.slice(1)
          : message
      } catch (error: unknown) {
        notificationsStore.addNotification({
          message: getApiErrorMessage(error, 'Error while importing contacts'),
          type: 'error',
        })
        throw error
      }

      notificationsStore.addNotification({ message, type: 'success' })
      await loadContacts(true)
      void loadFacets().catch(() => {})
      void loadGroups().catch(() => {})
      void loadSegments().catch(() => {})
    } finally {
      loading.value = false
    }
  }

  async function loadGroups(): Promise<void> {
    try {
      const response = await apiFetch<{ data: EntitiesContactGroup[] }>(
        '/v1/contacts/groups',
      )
      groups.value = response.data ?? []
    } catch (error: unknown) {
      notificationsStore.addNotification({
        message: getApiErrorMessage(
          error,
          'Error while loading contact groups',
        ),
        type: 'error',
      })
      throw error
    }
  }

  async function loadFacets(): Promise<void> {
    try {
      const response = await apiFetch<{ data: EntitiesContactFacets }>(
        '/v1/contacts/facets',
      )
      facets.value = response.data ?? null
    } catch (error: unknown) {
      notificationsStore.addNotification({
        message: getApiErrorMessage(
          error,
          'Error while loading contact filters',
        ),
        type: 'error',
      })
      throw error
    }
  }

  async function loadSegments(): Promise<void> {
    try {
      const response = await apiFetch<{ data: EntitiesSegment[] }>(
        '/v1/segments',
      )
      segments.value = response.data ?? []
      if (
        currentSegment &&
        !segments.value.some((item) => item.id === currentSegment)
      ) {
        currentSegment = null
        segment.value = null
      }
    } catch (error: unknown) {
      notificationsStore.addNotification({
        message: getApiErrorMessage(error, 'Error while loading segments'),
        type: 'error',
      })
      throw error
    }
  }

  async function previewSegment(
    filter: EntitiesContactFilter,
  ): Promise<EntitiesSegment> {
    const response = await apiFetch<{ data: EntitiesSegment }>(
      '/v1/segments/preview',
      { method: 'POST', body: { filter } },
    )
    return response.data
  }

  async function saveSegment(
    input: SegmentInput,
    id?: string,
  ): Promise<EntitiesSegment> {
    const response = await apiFetch<{ data: EntitiesSegment }>(
      id ? `/v1/segments/${id}` : '/v1/segments',
      { method: id ? 'PUT' : 'POST', body: input },
    )
    notificationsStore.addNotification({
      message: id ? 'Segment updated' : 'Segment saved',
      type: 'success',
    })
    await loadSegments().catch(() => {})
    if (id && id === currentSegment) {
      await loadContacts(true)
    }
    return response.data
  }

  async function deleteSegment(id: string): Promise<void> {
    try {
      await apiFetch(`/v1/segments/${id}`, { method: 'DELETE' })
    } catch (error: unknown) {
      notificationsStore.addNotification({
        message: getApiErrorMessage(error, 'Error while deleting segment'),
        type: 'error',
      })
      throw error
    }
    notificationsStore.addNotification({
      message: 'Segment deleted. Its contacts are kept.',
      type: 'success',
    })
    const wasActive = id === currentSegment
    await loadSegments().catch(() => {})
    if (wasActive) {
      await loadContacts({ force: true, segment: null })
    }
  }

  async function renameGroup(oldName: string, newName: string): Promise<void> {
    const trimmedName = newName.trim()
    loading.value = true
    try {
      await apiFetch(`/v1/contacts/groups/${encodeURIComponent(oldName)}`, {
        method: 'PUT',
        body: { name: trimmedName },
      })
      notificationsStore.addNotification({
        message: 'Group renamed successfully',
        type: 'success',
      })
      if (currentGroup === oldName) {
        currentGroup = trimmedName
        group.value = trimmedName
      }
      await loadGroups()
      await loadContacts(true)
    } catch (error: unknown) {
      notificationsStore.addNotification({
        message: getApiErrorMessage(error, 'Error while renaming group'),
        type: 'error',
      })
      throw error
    } finally {
      loading.value = false
    }
  }

  async function deleteGroup(name: string): Promise<void> {
    loading.value = true
    try {
      await apiFetch(`/v1/contacts/groups/${encodeURIComponent(name)}`, {
        method: 'DELETE',
      })
      notificationsStore.addNotification({
        message: 'Group deleted successfully',
        type: 'success',
      })
      if (currentGroup === name) {
        currentGroup = null
        group.value = null
      }
      await loadGroups()
      await loadContacts(true)
    } catch (error: unknown) {
      notificationsStore.addNotification({
        message: getApiErrorMessage(error, 'Error while deleting group'),
        type: 'error',
      })
      throw error
    } finally {
      loading.value = false
    }
  }

  function resetState() {
    loadContactsGeneration++
    contacts.value = []
    groups.value = []
    group.value = null
    filters.value = emptyContactFilters()
    facets.value = null
    segments.value = []
    segment.value = null
    total.value = 0
    loading.value = false
    search.value = ''
    currentSkip = 0
    currentLimit = DEFAULT_LIMIT
    currentGroup = null
    currentFilters = emptyContactFilters()
    currentSegment = null
  }

  return {
    contacts,
    groups,
    group,
    filters,
    facets,
    segments,
    segment,
    total,
    loading,
    search,
    loadContacts,
    loadGroups,
    loadFacets,
    loadSegments,
    previewSegment,
    saveSegment,
    deleteSegment,
    renameGroup,
    deleteGroup,
    saveContacts,
    updateContact,
    deleteContact,
    uploadCsv,
    resetState,
  }
})
