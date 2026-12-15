import type {
  EntitiesContactArea,
  EntitiesContactStage,
} from '~~/shared/types/api'

export interface ContactFilters {
  brand: string | null
  interest: string | null
  stage: EntitiesContactStage | null
  area: 'valley' | 'outside' | 'unknown' | null
  consent: 'subscribed' | 'opted_out' | null
}

export function emptyContactFilters(): ContactFilters {
  return { brand: null, interest: null, stage: null, area: null, consent: null }
}

export function hasContactFilters(filters: ContactFilters): boolean {
  return Object.values(filters).some((value) => value !== null)
}

/** Stages in pipeline order with the label and colour shown in the UI. */
export const CONTACT_STAGES: {
  value: EntitiesContactStage
  title: string
  color: string
}[] = [
  { value: 'new', title: 'New lead', color: 'info' },
  { value: 'contacted', title: 'Contacted', color: 'primary' },
  { value: 'booked', title: 'Booked', color: 'warning' },
  { value: 'customer', title: 'Customer', color: 'success' },
  { value: 'not_interested', title: 'Not interested', color: 'secondary' },
  { value: 'stopped', title: 'Stopped', color: 'secondary' },
  { value: 'lost', title: 'Lost', color: 'error' },
]

export const CONTACT_AREAS: {
  value: EntitiesContactArea | 'unknown'
  title: string
}[] = [
  { value: 'valley', title: 'Kathmandu Valley' },
  { value: 'outside', title: 'Outside valley' },
  { value: 'unknown', title: 'Unknown' },
]

export function stageTitle(stage: string | null | undefined): string {
  return (
    CONTACT_STAGES.find((item) => item.value === stage)?.title ?? 'New lead'
  )
}

export function stageColor(stage: string | null | undefined): string {
  return CONTACT_STAGES.find((item) => item.value === stage)?.color ?? 'info'
}

export function areaTitle(area: string | null | undefined): string {
  return CONTACT_AREAS.find((item) => item.value === (area || 'unknown'))!.title
}
