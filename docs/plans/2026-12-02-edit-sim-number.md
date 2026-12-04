# Edit a phone's SIM number from the dashboard — 2 Dec 2026

Planned by Claude, implemented by DeepSeek (opencode), verified by Claude.

## Problem
At login the Android app auto-fills SIM1/SIM2 numbers from the SIM card. Some
SIMs report an old/stale number, so the phone registers under the wrong
number. The app then sends that wrong number as `owner` on every heartbeat,
received SMS and missed call (it is stored locally in
`SETTINGS_SIM1_PHONE_NUMBER` / `SETTINGS_SIM2_PHONE_NUMBER`). Changing the
number only on the server is not enough: the phone would keep reporting the
old one. So: edit on the web, rename on the server, and let the app pick up the
corrected number.

## 1. API (Go, `api/`)

### Rename endpoint (user auth)
`PUT /v1/phones/:phoneID/phone-number`, body `{ "phone_number": "+9779705434891" }`.
- Validate E.164 (same `phoneNumberRule` the other phone requests use).
- Load the phone by ID scoped to the user (404 if not theirs).
- 422 if the user already has another phone with that number.
- In one DB transaction:
  1. `phones.phone_number` = new number.
  2. Every `phone_api_keys` row of the user whose `phone_ids` contains this
     phone ID: replace the old number with the new one in `phone_numbers`.
  3. Move history so the inbox keeps working: `UPDATE messages SET owner = new
     WHERE user_id = ? AND owner = old`, same for `message_threads.owner`,
     `heartbeats.owner`, `heartbeat_monitors.owner`, and the user's
     `active_phone_id`/owner fields if any reference the number (check
     `entities/user.go`). Only rows of this user.
- Clear any cached phone lookups for the old and new number (see how
  `PhoneService` / cache invalidation is done on delete or upsert).
- Emit an event like the existing `phone.updated` so the dashboard refreshes.
- Return the updated phone.
- Follow the layers used elsewhere: request struct in `requests/`, validator
  method in `validators/phone_handler_validator.go`, service method in
  `services/phone_service.go`, repository methods (GORM) for the multi-table
  update, handler + swagger comments in `handlers/phone_handler.go`.
- Tests: request sanitize, validator (bad number, duplicate number), service
  (calls repo with old/new), following existing test patterns.

### "Who am I" endpoint for the app (phone API key auth)
`GET /v1/phones/me` registered in `RegisterPhoneAPIKeyRoutes` (next to
`PUT /v1/phones/fcm-token`). Returns the phones linked to the calling phone API
key (`phone_ids`), each with `id`, `phone_number`, `sim`, `name`. Look at how
`UpsertFCMToken` reads the phone API key from the auth context.

## 2. Web (Nuxt, `web/`)
- Settings → phone editor dialog (`pages/settings/index.vue`, where
  "Phone name" is): add "Phone number" field with an "Edit" (pencil) button.
  Editing opens a small confirm dialog: new number input (normalised with
  libphonenumber-js, region from the current number), a warning text:
  "Messages, threads and heartbeats move to the new number. The phone app
  updates itself on its next heartbeat (within 15 minutes) or when it is
  opened." → calls the new endpoint via `stores/phones.ts`
  (`updatePhoneNumber(phoneID, number)`), then reloads phones and, if the
  edited phone was the selected owner, switches `phonesStore.owner` to the new
  number.
- Show API validation errors (duplicate / invalid) inline.
- Also show the phone's SIM slot (SIM 1 / SIM 2) next to the number so the
  user knows which SIM they are editing.

## 3. Android (`android/`)
- `HttpSmsApiService.kt`: add `getMyPhones()` calling `GET /v1/phones/me`
  (same auth headers as the other phone-API-key calls).
- Sync: on app start (`MainActivity` / `MainViewModel.initialize`) and after
  each successful heartbeat (`HeartbeatWorker` or wherever heartbeats are
  sent), fetch `/v1/phones/me`; for SIM1/SIM2 entries, if the server number
  differs from `Settings.getSIM1PhoneNumber` / `getSIM2PhoneNumber`, save the
  server value (`Settings.setSIM1PhoneNumber`, etc.). Log with Timber. Never
  crash on network errors.
- Settings screen (`ui/settings/SettingsActivityContent.kt`, SIMs tab): show the
  number as now, plus a small "Updated from dashboard" hint is NOT needed —
  keep UI unchanged except the number reflecting the new value.
- Keep min SDK and existing behaviour; no new permissions.

## Verify
- `api/`: `go build ./... && go vet ./pkg/... && go test ./pkg/...`
  (`TestHeartbeatService_RestartsChecksAfterHistoryExpires` already fails on
  main; ignore only that).
- `web/`: eslint, prettier on touched files, `pnpm test`, `nuxt build`.
- `android/`: `./gradlew :app:assembleDebug` with JDK 17.
