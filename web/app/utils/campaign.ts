import type { EntitiesBulkMessage } from '../../shared/types/api'

export type CampaignSegmentKey = 'delivered' | 'sent' | 'waiting' | 'failed'

export interface CampaignSegment {
  key: CampaignSegmentKey
  label: string
  count: number
}

export function cleanCampaignName(requestId: string): string {
  if (requestId.startsWith('bulk-csv-'))
    return requestId.replace(/^bulk-csv-/, '') + '.csv'
  if (requestId.startsWith('bulk-xls-'))
    return requestId.replace(/^bulk-xls-/, '') + '.xlsx'
  if (requestId.startsWith('bulk-compose-')) return 'Composed message'
  const newFormatMatch = requestId.match(/^bulk-[0-9A-Za-z]+-(.+)$/)
  if (newFormatMatch?.[1]) return newFormatMatch[1]
  return requestId.replace(/^bulk-/, '')
}

export function campaignTotal(campaign: EntitiesBulkMessage): number {
  return Math.max(
    campaign.total ?? 0,
    campaign.delivered_count +
      campaign.sent_count +
      campaign.pending_count +
      campaign.scheduled_count +
      campaign.failed_count +
      campaign.expired_count,
  )
}

export function campaignFailedCount(campaign: EntitiesBulkMessage): number {
  return campaign.failed_count + campaign.expired_count
}

export function campaignSegments(
  campaign: EntitiesBulkMessage,
): CampaignSegment[] {
  return [
    {
      key: 'delivered',
      label: 'Delivered',
      count: campaign.delivered_count,
    },
    { key: 'sent', label: 'Sent', count: campaign.sent_count },
    {
      key: 'waiting',
      label: 'Waiting',
      count: campaign.pending_count + campaign.scheduled_count,
    },
    {
      key: 'failed',
      label: 'Failed',
      count: campaignFailedCount(campaign),
    },
  ]
}

export function campaignSegmentPercent(count: number, total: number): number {
  if (total <= 0 || count <= 0) return 0
  return (count / total) * 100
}

const legacyFailureReasons: Record<string, string> = {
  'UNKNOWN:111':
    'MODEM_ERROR (111): The SIM modem rejected the SMS. Check the SIM has SMS balance and network signal.',
  'UNKNOWN:101':
    'RIL_SMS_SEND_FAIL_RETRY (101): The modem asked to retry the SMS.',
}

export function failureReasonLabel(reason?: string | null): string {
  if (!reason) return '—'
  return legacyFailureReasons[reason.trim()] ?? reason
}
