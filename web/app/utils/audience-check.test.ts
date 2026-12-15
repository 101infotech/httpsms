import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { EntitiesAudienceCheck } from '../../shared/types/api'
import {
  audienceReasons,
  audienceSummary,
  mergeAudienceChecks,
} from './audience-check'

function check(
  overrides: Partial<EntitiesAudienceCheck> = {},
): EntitiesAudienceCheck {
  return {
    total: 1199,
    recipients: Array.from({ length: 1012 }, (_, index) => `+977984${index}`),
    opted_out: 0,
    stage: 7,
    already_received: 0,
    recent: 180,
    cap_days: 7,
    stage_rule: '',
    ...overrides,
  }
}

test('summarizes who is left out, largest reason first', () => {
  assert.equal(
    audienceSummary(check(), 41),
    '1,240 match → 1,012 will receive (180 messaged in the last 7 days, 41 opted out, 7 wrong stage for this template)',
  )
})

test('shows no reasons when everyone receives', () => {
  const all = check({ total: 2, recipients: ['a', 'b'], stage: 0, recent: 0 })
  assert.equal(audienceSummary(all), '2 match → 2 will receive')
  assert.deepEqual(audienceReasons(all), [])
})

test('merges chunked checks', () => {
  const merged = mergeAudienceChecks([
    check({ total: 3, recipients: ['a'], recent: 1, stage: 1 }),
    check({ total: 2, recipients: ['b'], recent: 0, stage: 0, opted_out: 1 }),
  ])
  assert.equal(merged.total, 5)
  assert.deepEqual(merged.recipients, ['a', 'b'])
  assert.equal(merged.recent, 1)
  assert.equal(merged.stage, 1)
  assert.equal(merged.opted_out, 1)
  assert.equal(merged.cap_days, 7)
})
