// Template variables and SMS length counting. The rendering rules mirror the
// API's entities/template_render.go so the preview matches what is sent.
import type {
  EntitiesBrandSignature,
  EntitiesContact,
  EntitiesTemplate,
} from '~~/shared/types/api'

export const TEMPLATE_VARIABLES = [
  { name: 'name', title: 'Full name', example: '{name|Hajur}' },
  { name: 'first_name', title: 'First name', example: '{first_name|Hajur}' },
  { name: 'business', title: 'Business', example: '{business}' },
  { name: 'brand', title: 'Brand', example: '{brand}' },
  { name: 'interest', title: 'Interest', example: '{interest|ghar}' },
  { name: 'city', title: 'City', example: '{city}' },
  { name: 'area', title: 'Area', example: '{area}' },
] as const

export type TemplateVariable = (typeof TEMPLATE_VARIABLES)[number]['name']

export const TEMPLATE_KINDS = [
  {
    value: 'sales',
    title: 'Sales',
    hint: 'Offers for leads who have not booked yet',
  },
  {
    value: 'news',
    title: 'News or event',
    hint: 'Updates and invitations any subscribed contact may get',
  },
  {
    value: 'customers',
    title: 'Customers',
    hint: 'Written for booked contacts and customers',
  },
] as const

export const TEMPLATE_LANGUAGES = [
  { value: 'ne', title: 'Nepali' },
  { value: 'en', title: 'English' },
] as const

export const MAX_TEMPLATE_CONTENT_LENGTH = 900

export type TemplateData = Record<TemplateVariable, string>

const VARIABLE_PATTERN = /\{\s*([A-Za-z_]+)\s*(?:\|([^{}\n]*))?\}/g
const KNOWN = new Set<string>(TEMPLATE_VARIABLES.map((item) => item.name))
const HONORIFICS = new Set([
  'mr',
  'mrs',
  'ms',
  'miss',
  'dr',
  'er',
  'ar',
  'sri',
  'shree',
])

export function emptyTemplateData(brand = ''): TemplateData {
  return {
    name: '',
    first_name: '',
    business: '',
    brand: brand.trim(),
    interest: '',
    city: '',
    area: '',
  }
}

/** True when the text uses at least one known variable. */
export function hasTemplateVariables(content: string): boolean {
  for (const match of content.matchAll(VARIABLE_PATTERN)) {
    if (KNOWN.has((match[1] ?? '').toLowerCase())) return true
  }
  return false
}

/** Names in {braces} that are not variables, such as a typo like {nmae}. */
export function unknownTemplateVariables(content: string): string[] {
  const unknown = new Set<string>()
  for (const match of content.matchAll(VARIABLE_PATTERN)) {
    const name = match[1] ?? ''
    if (!KNOWN.has(name.toLowerCase())) unknown.add(name)
  }
  return [...unknown].sort()
}

/** Replaces each variable with its value, or its fallback when empty. */
export function renderTemplate(content: string, data: TemplateData): string {
  return content.replace(
    VARIABLE_PATTERN,
    (placeholder, name: string, fallback?: string) => {
      const key = name.toLowerCase()
      if (!KNOWN.has(key)) return placeholder
      const value = (data[key as TemplateVariable] ?? '').trim()
      return value === '' ? (fallback ?? '').trim() : value
    },
  )
}

function displayName(name: string): string {
  const cleaned = name.split(/\s+/).filter(Boolean).join(' ')
  return /\p{L}/u.test(cleaned) ? cleaned : ''
}

function firstName(name: string): string {
  for (const word of name.split(/\s+/).filter(Boolean)) {
    if (HONORIFICS.has(word.toLowerCase().replace(/\.$/, ''))) continue
    return word
  }
  return ''
}

/**
 * Variable values for a contact. Without a contact (a typed number) every
 * variable uses its fallback, except {brand}, which comes from the template.
 */
export function templateDataFor(
  contact: EntitiesContact | null | undefined,
  brand = '',
  language = 'ne',
): TemplateData {
  const data = emptyTemplateData(brand)
  if (!contact) return data

  data.name = displayName(contact.name ?? '')
  data.first_name = firstName(data.name)
  data.business = (contact.business_name ?? '').trim()
  if (!data.brand && contact.brands?.length) data.brand = contact.brands[0]!
  if (contact.interests?.length) data.interest = contact.interests[0]!
  for (const [key, value] of Object.entries(contact.properties ?? {})) {
    if (key.trim().toLowerCase() === 'city') data.city = String(value).trim()
  }
  if (contact.area === 'valley') {
    data.area = language === 'ne' ? 'काठमाडौं उपत्यका' : 'Kathmandu Valley'
  }
  return data
}

/** The template text with its brand signature on a new line, when it has one. */
export function composeTemplate(
  template: Pick<EntitiesTemplate, 'content' | 'add_signature' | 'brand'>,
  signatures: EntitiesBrandSignature[],
): string {
  const signature = (
    signatures.find((item) => item.brand === template.brand)?.signature ?? ''
  ).trim()
  if (!template.add_signature || !signature) return template.content
  return `${template.content.replace(/[ \n]+$/, '')}\n${signature}`
}

const GSM7_BASIC_CHARACTERS = new Set(
  '@£$¥èéùìòÇ\nØø\rÅåΔ_ΦΓΛΩΠΨΣΘΞÆæßÉ !"#¤%&\'()*+,-./0123456789:;<=>?¡ABCDEFGHIJKLMNOPQRSTUVWXYZÄÖÑÜ§¿abcdefghijklmnopqrstuvwxyzäöñüà',
)
const GSM7_EXTENSION_CHARACTERS = new Set('^{}\\[~]|€')

export interface SmsLength {
  length: number
  parts: number
  encoding: 'GSM-7' | 'UCS-2'
  /** Characters that fit in one part with this encoding. */
  perPart: number
}

/**
 * Counts SMS parts. Plain Latin text fits 160 characters in one part (153 per
 * part when split); any Nepali or other Unicode character switches the whole
 * message to 70 (67 when split).
 */
export function smsLength(text: string): SmsLength {
  const gsm7 = [...text].every(
    (character) =>
      GSM7_BASIC_CHARACTERS.has(character) ||
      GSM7_EXTENSION_CHARACTERS.has(character),
  )
  const length = gsm7
    ? [...text].reduce(
        (total, character) =>
          total + (GSM7_EXTENSION_CHARACTERS.has(character) ? 2 : 1),
        0,
      )
    : text.length
  const single = gsm7 ? 160 : 70
  const multi = gsm7 ? 153 : 67
  const parts =
    length === 0 ? 0 : length <= single ? 1 : Math.ceil(length / multi)
  return {
    length,
    parts,
    encoding: gsm7 ? 'GSM-7' : 'UCS-2',
    perPart: parts > 1 ? multi : single,
  }
}

export function templateKindTitle(kind: string): string {
  return TEMPLATE_KINDS.find((item) => item.value === kind)?.title ?? kind
}

export function templateLanguageTitle(language: string): string {
  return (
    TEMPLATE_LANGUAGES.find((item) => item.value === language)?.title ??
    language
  )
}
