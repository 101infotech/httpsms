import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { EntitiesContact } from '../../shared/types/api'
import {
  composeTemplate,
  hasTemplateVariables,
  renderTemplate,
  smsLength,
  templateDataFor,
  unknownTemplateVariables,
} from './sms-template'

function contact(overrides: Partial<EntitiesContact> = {}): EntitiesContact {
  return {
    id: 'c1',
    user_id: 'u1',
    name: 'Er. Ram Bahadur Thapa',
    business_name: '',
    emails: [],
    phone_numbers: ['+9779841000001'],
    groups: [],
    brands: ['Saubhagya Ghar'],
    interests: ['Naksa Pass', '3D Design'],
    stage: 'new',
    area: 'valley',
    opt_out_reason: '',
    properties: { City: 'Lalitpur' },
    created_at: '2026-12-15T00:00:00Z',
    updated_at: '2026-12-15T00:00:00Z',
    ...overrides,
  } as EntitiesContact
}

// These cases match api/pkg/entities/template_render_test.go.
test('renders values and fallbacks like the API', () => {
  const data = templateDataFor(contact(), 'Saubhagya Construction', 'en')
  assert.equal(
    renderTemplate(
      'Hi {first_name}, {name}: {interest} in {city} ({area}) by {brand}. Biz: {business|friend}',
      data,
    ),
    'Hi Ram, Er. Ram Bahadur Thapa: Naksa Pass in Lalitpur (Kathmandu Valley) by Saubhagya Construction. Biz: friend',
  )
})

test('typed numbers use fallbacks and the template brand', () => {
  const data = templateDataFor(null, 'Kurakani Gharko', 'ne')
  assert.equal(
    renderTemplate('नमस्ते { name | हजुर }, {brand} · {city}', data),
    'नमस्ते हजुर, Kurakani Gharko · ',
  )
})

test('keeps unknown names and ignores case', () => {
  const data = templateDataFor(contact({ name: 'Sita' }), '', 'ne')
  assert.equal(
    renderTemplate('{NAME} {nmae} {x|y} {}', data),
    'Sita {nmae} {x|y} {}',
  )
  assert.deepEqual(unknownTemplateVariables('{NAME} {nmae} {x|y} {nmae}'), [
    'nmae',
    'x',
  ])
  assert.equal(hasTemplateVariables('Hi {Name|there}'), true)
  assert.equal(hasTemplateVariables('Price {50%} off'), false)
})

test('phone-number names fall back and Nepali area is used', () => {
  const data = templateDataFor(
    contact({ name: '+977 9841000000', interests: [], properties: {} }),
    '',
    'ne',
  )
  assert.equal(data.name, '')
  assert.equal(data.brand, 'Saubhagya Ghar')
  assert.equal(data.area, 'काठमाडौं उपत्यका')
  assert.equal(
    renderTemplate('Namaste {first_name|Hajur}', data),
    'Namaste Hajur',
  )
})

test('appends the brand signature when asked', () => {
  const signatures = [
    {
      user_id: 'u1',
      brand: 'Saubhagya Construction',
      signature: ' - Saubhagya Construction ',
      updated_at: '',
    },
  ]
  const template = {
    content: 'Free site visit this week.\n',
    add_signature: true,
    brand: 'Saubhagya Construction',
  }
  assert.equal(
    composeTemplate(template, signatures),
    'Free site visit this week.\n- Saubhagya Construction',
  )
  assert.equal(
    composeTemplate({ ...template, add_signature: false }, signatures),
    template.content,
  )
  assert.equal(
    composeTemplate({ ...template, brand: 'Other' }, signatures),
    template.content,
  )
})

test('counts SMS parts for Latin and Nepali text', () => {
  assert.deepEqual(smsLength(''), {
    length: 0,
    parts: 0,
    encoding: 'GSM-7',
    perPart: 160,
  })
  assert.equal(smsLength('a'.repeat(160)).parts, 1)
  assert.equal(smsLength('a'.repeat(161)).parts, 2)
  assert.equal(smsLength('[]'.repeat(40)).length, 160)

  const nepali = smsLength('न'.repeat(70))
  assert.equal(nepali.encoding, 'UCS-2')
  assert.equal(nepali.parts, 1)
  assert.equal(smsLength('न'.repeat(71)).parts, 2)
  assert.equal(smsLength(`${'a'.repeat(100)}न`).parts, 2)
  assert.equal(smsLength('न'.repeat(135)).parts, 3)
})
