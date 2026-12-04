# SMS send errors (UNKNOWN:111) + bulk campaign tracking & resend — 2 Dec 2026

Planned by Claude, implemented by DeepSeek (opencode), verified by Claude.
Run AFTER `2026-12-02-edit-sim-number.md` is merged into the working tree.

## A. "UNKNOWN:111" send failures

### What it is
`android/.../SentReceiver.kt` maps only five `SmsManager.RESULT_ERROR_*` codes;
everything else becomes `UNKNOWN:<code>`. Code **111 is
`SmsManager.RESULT_RIL_MODEM_ERR`**: the radio modem rejected the send.
Typical causes on NTC/Ncell: no SMS balance/pack on the SIM, sending on the
wrong SIM subscription, transient network/modem state, or bursts too fast.

### A1. Android: readable failure reasons
- New `SmsResultCodes.kt` (object) mapping every documented `SmsManager`
  `RESULT_*` code (1–8 `RESULT_ERROR_*`, 10–31 `RESULT_*`, 100–120
  `RESULT_RIL_*`, plus `RESULT_RIL_MODEM_ERR` = 111,
  `RESULT_RIL_SMS_SEND_FAIL_RETRY` = 101, `RESULT_RIL_NETWORK_REJECT` = 102,
  `RESULT_RIL_RADIO_NOT_AVAILABLE` = 100, …) to a stable name and a short
  human hint, e.g. `MODEM_ERROR (111): the SIM modem rejected the SMS. Check the
  SIM has SMS balance and network signal.` Use the `SmsManager` constants where
  the compile SDK has them, literal ints otherwise (with a comment).
- `SentReceiver` reports `"<NAME> (<code>): <hint>"` as the failure reason
  instead of `UNKNOWN:<code>`; keep the existing five names unchanged at the
  start of the string so old filters still match.
- Also include `intent.getIntExtra("errorCode", -1)` (radio error detail) when
  present, appended as ` [radio <n>]`.

### A2. Android: send on the right SIM
`SmsManagerService.getSmsManager` maps SIM1/SIM2 to
`activeSubscriptionInfoList[0]/[1]`, which is list order, not slot order
(breaks with eSIM or a single SIM in slot 2). Use
`getActiveSubscriptionInfoForSimSlotIndex(0)` for SIM1 and `(1)` for SIM2,
falling back to the current behaviour, then to the default SMS subscription.
`messageParts()` must divide using the same SIM's `SmsManager` (pass `sim`).
Keep the EmergencyNumber NPE fallback.

### A3. API: automatic retry of transient failures
Today `MessageService.HandleMessageFailed` marks the message failed with no
retry (only expired messages are retried via
`createMessageSendRetryEvent` / `EventTypeMessageSendRetry`).
- If the failure reason starts with a transient code name —
  `MODEM_ERROR`, `RIL_SMS_SEND_FAIL_RETRY`, `NO_SERVICE`, `RADIO_OFF`,
  `RADIO_NOT_AVAILABLE`, `NETWORK_ERROR`, `GENERIC_FAILURE`, `LIMIT_EXCEEDED`,
  or legacy `UNKNOWN:111` / `UNKNOWN:101` — and
  `message.SendAttemptCount < message.MaxSendAttempts`, reuse the existing
  retry path (same one expired messages use) with a delay of
  `2^attempt * 30s` (cap 10 min), instead of finalising as failed. Otherwise
  keep current behaviour (status failed, webhook `message.phone.failed`).
- Read the retry listener first and make sure it resets status to pending and
  notifies the phone again; do not add a second retry mechanism.
- Tests for the transient/non-transient decision and attempt limit.

## B. Bulk campaign tracking + resend failed

Campaigns already exist: messages whose `request_id LIKE 'bulk-%'`
(`gormMessageRepository.GetBulkMessages`, `GET /v1/bulk-messages` returns
counts per request_id, latest 10). Compose sends use `bulk-compose-<ts>`.

### B1. API
- `GET /v1/bulk-messages` gains `skip`/`limit` (default 20, max 100) so the
  campaign list can page beyond 10. Keep the response shape.
- `GET /v1/bulk-messages/:requestID` → the single campaign summary
  (`entities.BulkMessage`), 404 if none for this user.
- `GET /v1/bulk-messages/:requestID/messages?status=&skip=&limit=` → that
  campaign's messages for this user (no Turnstile), newest first, optional
  status filter (`pending|scheduled|sending|sent|delivered|failed|expired`).
- `POST /v1/bulk-messages/:requestID/resend` body
  `{ "statuses": ["failed","expired"] }` (default both) → re-queue those
  messages of this campaign through the existing retry mechanism: reset
  `send_attempt_count` to 0, clear `failure_reason`, set status pending /
  scheduled as the normal send pipeline expects, then dispatch the same event
  the original send/retry path uses so the phone is notified and the phone's
  rate limit (`messages_per_minute`) and send schedule still apply. Only rows
  of this user and this request_id. Return `{ "requeued": <n> }`.
  Max 5000 per call (paginate internally).
- requestID path param must start with `bulk-` and be ≤ 255 chars.
- Layers/tests as usual (request, validator, service, repository, handler,
  swagger).

### B2. Web
- `pages/bulk-messages/index.vue`: the history section becomes **Campaigns**:
  one card per campaign with name (existing `cleanName`), created time, a
  stacked progress bar (delivered / sent / pending+scheduled / failed+expired
  using success / primary / gold / error colours), counts, and actions:
  "View" and "Resend failed (n)" (only when failed+expired > 0, with a confirm
  dialog). "Load more" paging.
- New page `pages/bulk-messages/[requestId].vue` (auth): header with campaign
  name + summary counts + the same progress bar, status filter chips, a table
  of messages (recipient with contact name if known, status pill, failure
  reason in readable form, phone/SIM, sent time), "Resend failed" button,
  auto-refresh every 15s while anything is pending/sending, and a link back.
- After compose send succeeds, link to the new campaign page instead of search.
- Saubhagya styling as on the other pages.

## Verify
- `api/`: `go build ./... && go vet ./pkg/... && go test ./pkg/...`
  (ignore only `TestHeartbeatService_RestartsChecksAfterHistoryExpires`).
- `web/`: eslint, prettier on touched files, `pnpm test`, `nuxt build`.
- `android/`: `sh ./gradlew :app:assembleDebug` (JDK 17).
