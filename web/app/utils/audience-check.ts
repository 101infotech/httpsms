// Summaries of the bulk send guardrail check for the send page.
import type { EntitiesAudienceCheck } from '~~/shared/types/api'

export interface AudienceReason {
  key: 'opted_out' | 'stage' | 'already_received' | 'recent'
  count: number
  label: string
}

function plural(count: number, one: string, many: string): string {
  return `${count.toLocaleString()} ${count === 1 ? one : many}`
}

/**
 * The reasons recipients are left out, largest first. optedOutBefore counts
 * opted-out contacts the page already dropped from groups and segments.
 */
export function audienceReasons(
  check: EntitiesAudienceCheck,
  optedOutBefore = 0,
): AudienceReason[] {
  const reasons: AudienceReason[] = [
    {
      key: 'recent',
      count: check.recent,
      label: `messaged in the last ${check.cap_days || 7} days`,
    },
    {
      key: 'opted_out',
      count: check.opted_out + optedOutBefore,
      label: 'opted out',
    },
    {
      key: 'stage',
      count: check.stage,
      label: 'wrong stage for this template',
    },
    {
      key: 'already_received',
      count: check.already_received,
      label: 'already got this template',
    },
  ]
  return reasons
    .filter((reason) => reason.count > 0)
    .sort((a, b) => b.count - a.count)
}

/** "1,240 match → 1,012 will receive (180 messaged in the last 7 days, 41 opted out)". */
export function audienceSummary(
  check: EntitiesAudienceCheck,
  optedOutBefore = 0,
): string {
  const matched = check.total + optedOutBefore
  const receiving = check.recipients.length
  const reasons = audienceReasons(check, optedOutBefore)
  const head = `${plural(matched, 'match', 'match')} → ${plural(receiving, 'will receive', 'will receive')}`
  if (reasons.length === 0) return head
  return `${head} (${reasons.map((reason) => `${reason.count.toLocaleString()} ${reason.label}`).join(', ')})`
}

/** Merges checks of several chunks of recipients into one result. */
export function mergeAudienceChecks(
  checks: EntitiesAudienceCheck[],
): EntitiesAudienceCheck {
  return checks.reduce<EntitiesAudienceCheck>(
    (total, check) => ({
      total: total.total + check.total,
      recipients: [...total.recipients, ...check.recipients],
      opted_out: total.opted_out + check.opted_out,
      stage: total.stage + check.stage,
      already_received: total.already_received + check.already_received,
      recent: total.recent + check.recent,
      cap_days: check.cap_days,
      stage_rule: check.stage_rule,
    }),
    {
      total: 0,
      recipients: [],
      opted_out: 0,
      stage: 0,
      already_received: 0,
      recent: 0,
      cap_days: 0,
      stage_rule: '',
    },
  )
}
