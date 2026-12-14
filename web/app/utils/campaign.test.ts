import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { EntitiesBulkMessage } from '../../shared/types/api'
import {
  bulkBatchPlan,
  formatDuration,
  campaignFailedCount,
  campaignSegments,
  campaignSegmentPercent,
  campaignTotal,
  cleanCampaignName,
  failureReasonLabel,
} from './campaign'

function campaign(
  overrides: Partial<EntitiesBulkMessage> = {},
): EntitiesBulkMessage {
  return {
    created_at: '2026-12-02T10:00:00Z',
    delivered_count: 4,
    expired_count: 2,
    failed_count: 3,
    pending_count: 5,
    request_id: 'bulk-compose-1700000000000',
    scheduled_count: 1,
    sent_count: 6,
    total: 21,
    ...overrides,
  }
}

test('campaign segments combine waiting and failed statuses', () => {
  const segments = campaignSegments(campaign())

  assert.deepEqual(
    segments.map((segment) => [segment.key, segment.count]),
    [
      ['delivered', 4],
      ['sent', 6],
      ['waiting', 6],
      ['failed', 5],
    ],
  )
  assert.equal(campaignFailedCount(campaign()), 5)
  assert.equal(campaignTotal(campaign()), 21)
  assert.equal(campaignSegmentPercent(5, 20), 25)
  assert.equal(campaignSegmentPercent(5, 0), 0)
})

test('campaign names match the existing upload labels', () => {
  assert.equal(
    cleanCampaignName('bulk-compose-1700000000000'),
    'Composed message',
  )
  assert.equal(cleanCampaignName('bulk-csv-contacts'), 'contacts.csv')
  assert.equal(cleanCampaignName('bulk-xls-contacts'), 'contacts.xlsx')
  assert.equal(cleanCampaignName('bulk-abc123-launch.csv'), 'launch.csv')
})

test('legacy failure reasons get a readable label', () => {
  assert.equal(
    failureReasonLabel('UNKNOWN:111'),
    'MODEM_ERROR (111): The SIM modem rejected the SMS. Check the SIM has SMS balance and network signal.',
  )
  assert.equal(
    failureReasonLabel('MODEM_ERROR (111): the SIM modem rejected the SMS.'),
    'MODEM_ERROR (111): the SIM modem rejected the SMS.',
  )
  assert.equal(failureReasonLabel(undefined), '—')
})

test('bulk batch plan splits recipients into batches of 15', () => {
  assert.deepEqual(bulkBatchPlan(31, 15), {
    batches: 3,
    intervalSeconds: 60,
    durationMinutes: 3,
  })
  assert.deepEqual(bulkBatchPlan(1000, 12), {
    batches: 67,
    intervalSeconds: 75,
    durationMinutes: 84,
  })
  assert.equal(bulkBatchPlan(0, 15).batches, 0)
  assert.equal(bulkBatchPlan(15, undefined).intervalSeconds, 60)
  assert.equal(bulkBatchPlan(15, 30).intervalSeconds, 60)
})

test('durations read in minutes and hours', () => {
  assert.equal(formatDuration(5), '5 min')
  assert.equal(formatDuration(60), '1 h')
  assert.equal(formatDuration(84), '1 h 24 min')
})
