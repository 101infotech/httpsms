# Audience and content management — plan

Date: 2026-12-15. Status: draft for review. No personal data in this file; counts only.

## 1. What the leads data looks like today

| Source | Where | Rows | Unique valid NP mobiles |
|---|---|---:|---:|
| ERP "All Leads" export | `ERP Reconciliation/2026-12-15/erp_leads.csv` | 10,332 | 8,645 |
| Meta Leads Center (forms + CRM) | `Saubhagya Leads Center/2026-12-15/` | 7,192 | — |
| Meta Ads Manager exports | `Saubhagya Ads Manager/2026-12-15/all_leads.csv` | 4,863 | — |
| → Meta, Saubhagya Construction | | | 2,501 |
| → Meta, Saubhagya Ghar | | | 668 |
| → Meta, Kurakani Gharko | | | 1,532 |
| Reno & Cost SMS list | `Reno and Cost/reno_and_cost_unique_sms.csv` | 2,811 | 2,809 |
| Monthly call sheets (Baisakh, Jestha, June–Sept, 2026 tracker) | `*.xlsx` | ~1,000/sheet | not yet parsed |
| Old client list / contact sheet | `contact sheet .xlsx` | ~8,500 | not yet parsed |

**About 10,800 unique people** across the parsed sources. Findings:

- **Same person, many files.** The same number appears in ERP, Leads Center and Ads Manager exports, and in older copies (`Multi_ad_objects_leads_*`, `master_leads.xlsx`, `leads-2026-10-03`). Folder-per-export is why it feels unmanaged.
- **Brands overlap a little.** Kurakani ∩ Construction 236, Ghar ∩ Construction 39, Kurakani ∩ Ghar 13. A person can belong to more than one brand, so "brand" must be multi-valued, not a folder.
- **2,107 Meta leads are not in the ERP at all.** Nobody has followed them up through the ERP.
- **The ERP knows who must NOT get a sales SMS:** 364 booked/in-project or paid, 3,366 "Stopped", 211 "Out of Valley", 96 "Cancelled".
- **Free-text values are messy:** service is spelled 15+ ways (`Naksa pass`/`naksa pass`/`Naksa Pass`, `ibeam`/`iBeam`, `Renovaion`), location too (`kathmandu`/`kathamndu`), lead source `Facebook`/`facebook`/`Paid`.
- **The call sheets hold call outcomes** in Nepali-English (`nagarney`, `call lagena`, `paxi call garchu`, `booked`, `out of valley`). This is the best opt-out/interest signal there is, and it lives only in Excel.

## 2. Why "more groups" doesn't work

Today a contact has up to 20 free-text **groups** and one message goes to everyone in the chosen groups. To target "Construction leads in the valley who asked about Naksa Pass, not booked, not messaged this week" you would need a group for every combination. That's where the confusion comes from.

## 3. The model: one contact, a few fixed fields, saved filters

**One contact per phone number** (deduplicated), with **structured fields** instead of groups:

| Field | Values (controlled list) | Filled from |
|---|---|---|
| Brands | Saubhagya Construction, Saubhagya Ghar, Kurakani Gharko (multi) | source page/campaign |
| Interests | Naksa Pass, 3D Design, iBeam, Renovation, Storey Addition, Construction package (20K/30K/80K/100K), Free class (multi) | ERP service, form answers, ad name |
| Stage | New lead → Contacted → Meeting → Booked/Customer → Lost / Stopped | ERP status + call sheets |
| Area | Kathmandu Valley (KTM/Lalitpur/Bhaktapur) / Outside valley / Unknown, plus raw city | ERP location, form answers |
| Source | Facebook form, ERP, call sheet, old client list, manual | importer |
| First seen / last activity | dates | earliest/latest record |
| **SMS consent** | Subscribed / **Opted out** (never send marketing) | default subscribed; "nagarney", STOP replies, manual |
| Last marketing SMS | date + campaign | set automatically on send |

Groups stay, but only for **ad-hoc lists** (e.g. "Griha Pravesh event invitees").

**Segments** = saved filters over those fields, counted live:
*e.g. "Construction · Naksa Pass · Valley · New lead/Contacted · subscribed"*. A segment never goes stale — new imports fall into it automatically.

## 4. Content: templates instead of retyping

- **Templates** with a name, brand, language (Nepali/English), and variables: `{name}`, `{business}`, `{area}`, `{interest}`, with a fallback (`{name|Hajur}`).
- Live preview for a sample contact, character/segment count (Unicode Nepali = 70 chars/part), brand signature added automatically.
- **Campaign** = segment + template + schedule (uses the existing 15-per-batch scheduled sending, cancel works as today).

## 5. Guardrails so the same SMS doesn't hit everyone

On every campaign send, automatically excluded:
1. Opted-out contacts.
2. Anyone who got **any** marketing SMS in the last *N* days (frequency cap, default 7).
3. Anyone who already got **this** template.
4. Booked/customer stage for sales templates (unless the template is marked "customers").
The send screen shows: *"1,240 match → 1,012 will receive (180 messaged this week, 41 opted out, 7 booked)"*.

Inbound replies of `STOP`, `बन्द`, `nagarne` mark the contact opted out.

## 6. Organizing the files

A one-time + repeatable **import pipeline** (script in the Leads folder, extends the existing `reconcile.py`):

1. Read every source (ERP CSV, Leads Center, Ads Manager, Reno & Cost, call sheets, old client list).
2. Normalize phone (`+977 98XXXXXXXX`), map messy service/location/status values through a **mapping table** you can edit.
3. Merge to one row per phone, keep earliest first-seen, union of brands/interests, most advanced stage, opt-out wins.
4. Output `contacts_master.csv` in the app's upload format + a `needs_review.csv` (no phone, conflicting stage).
5. Upload into the app; re-running updates existing contacts (match on phone) instead of duplicating.

Raw exports move to `Leads/raw/<source>/<date>/`; only the master and review files are working copies.

## 7. Delivery in phases

| Phase | Scope |
|---|---|
| 1. Data | Mapping tables, merge script, master + review CSV, folder cleanup |
| 2. Contacts | Structured fields + opt-out + last-messaged on contacts; upsert-on-phone import; filters on contacts page |
| 3. Segments | Saved segments with live counts; pick a segment on the send page |
| 4. Templates | Template library, variables, preview, Nepali segment counter |
| 5. Guardrails | Frequency cap, already-received, booked exclusion, STOP handling, send-screen breakdown |

## 8. Decisions (2026-12-15)

- **Order:** data merge first (phase 1), then the app.
- **Frequency cap:** one marketing SMS per person per **7 days**, counted across all three brands.
- **"nagarney" in call sheets:** stage **not_interested**, still subscribed. Sales templates skip them; news/event templates can reach them.
- **ERP:** re-run the import on each ERP "All Leads" export; contacts update by phone. No live API sync for now.

## 9. Phase 1 result (first run, 2026-12-15)

Script: `Leads/Audience/build_master.py`, rules: `Leads/Audience/mappings.json`.

- **11,734 unique contacts** from ~55,000 source rows; 1,027 rows to review (no valid Nepal mobile — only prefixes 960–963, 970–972, 974–976, 980–982, 984–986, 988 are accepted, matching the app's phone validation).
- Stage: new 4,280 · contacted 3,096 · stopped 3,214 · booked 548 · customer 449 · not interested 177 · lost 67.
- Area: valley 7,767 · outside 1,935 · unknown 2,129.
- Brand: Construction 6,325 · Ghar 5,133 · Kurakani 1,791 (1,489 belong to more than one brand).
- 267 flagged `wrong_number` (remarks like "mistakenly ho"); they should never get SMS.

Stage values: `new`, `contacted`, `booked` (site visit/meeting), `customer` (paid / in project), `not_interested`, `stopped` (ERP Stopped), `lost` (cancelled).

## 10. Phase 2 result (2026-12-15)

Contacts now carry `brands`, `interests`, `stage`, `area`, `opted_out_at` and `opt_out_reason` (new columns, added by AutoMigrate; existing contacts become stage `new`, area unknown).

- **Import updates by phone.** A CSV row whose number already belongs to a contact updates it: non-empty name, brands, interests, stage and area replace the old values; phones, emails and groups are added; extra columns merge into properties. An imported `new` never resets a later stage, and an import never clears an opt-out. Duplicate rows inside one file become one contact.
- **CSV columns:** `Name`, `PhoneNumbers` required; `Emails`, `BusinessName`, `Groups`, `Brands`, `Interests`, `Stage`, `Area`, `OptedOut`, `OptOutReason` optional; any other column is stored as a property. Limit raised to 5,000 rows / 2 MB per file.
- **API:** `GET /v1/contacts` accepts `brand`, `interest`, `stage`, `area` (valley/outside/unknown) and `consent` (subscribed/opted_out). `GET /v1/contacts/facets` returns each value with its count.
- **Contacts page:** filter by brand, interest, stage, area and SMS consent with live counts; columns for stage (with a "No SMS" badge), brands & interests, area/city; the add/edit dialog edits all of these, and the phone field defaults to Nepal.
- **Upload files:** `build_master.py` writes `Leads/Audience/<date>/upload/contacts_01..03.csv`; all 11,734 rows pass the API validator. The 267 `wrong_number` contacts are imported as opted out.

Not in phase 2: last-marketing-SMS tracking (phase 5), segments on the send page (phase 3).

## 11. Phase 3 result (2026-12-15)

**Segments** are saved, named contact filters (`segments` table, created by AutoMigrate). Members are worked out each time a segment is used, so new imports join automatically.

- **Filter rules:** each box (brands, interests, stages, areas, groups) matches *any* of its values; boxes combine with AND; consent can be everyone, subscribed or opted out. Example: brands = Construction, stages = new or contacted, areas = valley or unknown.
- **API:** `GET/POST /v1/segments`, `GET/PUT/DELETE /v1/segments/{id}`, `POST /v1/segments/preview` (counts an unsaved filter). Each segment returns `count` and `sendable_count` (not opted out). `GET /v1/contacts?segment={id}` lists a segment's contacts and can be narrowed further by the other filters. Names are unique per user (case-insensitive); at most 100 segments. Deleting an account deletes its segments.
- **Contacts page:** a Segments row (click to view, ⋮ to edit or delete, "New segment"), and "Save as segment" next to the filters. The segment dialog shows a live count while you edit.
- **Send page:** a Segments picker beside Contact groups. Contacts who opted out are left out of both segments and groups, and the recipient chip says how many.

Not yet: typed-in numbers are not checked against opt-outs, and there is no 7-day cap or "already received" check — both are phase 5. Templates are phase 4.

## 12. Phase 4 result (2026-12-16)

**Templates** are reusable messages (`templates` table) with a name, brand, type, language, text and an "add the brand signature" switch. **Brand signatures** (`brand_signatures` table, one per brand) are added on their own line at the end of that brand's templates.

- **Variables:** `{name}`, `{first_name}`, `{business}`, `{brand}`, `{interest}`, `{city}`, `{area}`, each with an optional fallback after `|`, e.g. `{first_name|Hajur}`. Names that are really phone numbers count as empty, and honorifics (Er., Dr., Mr.) are skipped for `{first_name}`. `{brand}` is the template's brand, or the contact's first brand; `{interest}` is the contact's first interest; `{city}` comes from the City column; `{area}` is "काठमाडौं उपत्यका" / "Kathmandu Valley" for valley contacts. Unknown names such as `{nmae}` are rejected when saving or sending.
- **Types:** sales (leads who have not booked), news or event (any subscribed contact), customers (booked and customers). Stored now; phase 5 uses them to decide who a send may reach.
- **SMS length:** plain text is 160 characters per part (153 when split); any Nepali or other Unicode character makes the whole message 70 per part (67 when split). The editor counts parts for a chosen sample contact; the send page shows the range across all recipients after names are filled in.
- **API:** `GET/POST /v1/templates`, `GET/PUT/DELETE /v1/templates/{id}`, `GET/PUT /v1/templates/signatures`. At most 200 templates (900 characters of text each) and 20 signatures (120 characters). `POST /v1/messages/bulk-send` accepts `personalize: true` and an optional `template_id`; the server then fills in each recipient's variables from their saved contact (numbers without a contact get the fallbacks) and rejects any message longer than 1024 characters once filled in. Deleting an account deletes its templates and signatures.
- **Web:** a Templates page (sidebar) with search and type/brand filters, cards with Edit / Make a copy / Delete and a "Use" button, and a Brand signatures section. The editor inserts variables at the cursor and previews the message for any contact. The Bulk send page has a Template picker (or `?template={id}`), shows the first recipient's personalized message, and blocks sending while the text has an unknown variable.

Not yet: messages do not record which template they came from, so "already received this template" is phase 5. The CSV bulk upload does not use templates.

## 13. Phase 5 result (2026-12-16)

**Send guardrails** run on every send from the Bulk send page (compose). Each recipient is checked once, and the first reason that applies leaves them out:

1. **Opted out** — the contact has an opt-out (including the 267 wrong numbers and anyone who replied STOP). Numbers typed by hand are checked too.
2. **Stage rule of the template type** — *Sales* skips booked, customer and not interested; *Customers* reaches only booked contacts and customers; *News or event* and messages without a template have no stage rule. Numbers that are not saved contacts have no stage and pass this rule.
3. **Already got this template** — any earlier campaign sent with the same template that is pending, scheduled, sending, sent or delivered (failed, expired and cancelled messages do not count, so a failed number can be tried again).
4. **Messaged in the last 7 days** — any bulk SMS (compose or CSV upload, all brands, any request ID starting with `bulk-`) created in the last 7 days that is pending, scheduled, sending, sent or delivered. The campaign being sent does not count against itself, so its later chunks are not blocked. The sender can switch this rule off for one send ("Also send to people messaged in the last 7 days").

- **Send screen:** shows e.g. *"1,240 match → 1,012 will receive (180 messaged in the last 7 days, 41 opted out, 7 wrong stage for this template)"*, with a chip per reason and the template type's rule. Only the allowed numbers are sent, and the confirm dialog and batch plan use that count. Sending waits until the check for the current recipients, template and switch has finished.
- **API:** `POST /v1/audience/check` (`recipients` up to 20,000, optional `template_id`, `ignore_cap`) returns the allowed `recipients` and a count per reason. `POST /v1/messages/bulk-send` takes `guardrails: true` (and `ignore_cap`) to apply the same check on the server; the web app always sends it. Without `guardrails` the API behaves as before. A send with `template_id` records the campaign's template (`campaign_templates` table), which is what "already got this template" reads.
- **STOP replies:** an incoming SMS whose whole text is a stop word opts the number out: `STOP`, `unsubscribe`, `band`/`banda`, `sms band`, `nagarne`/`na garne`, `nagarnu(s)`, `napathaunu(s)`, `बन्द`, `बन्द गर्नुहोस्`, `नगर्ने`, `नपठाउनुहोस्` and similar (case and punctuation ignored). Longer messages such as "stop by the site tomorrow" do not count. Every contact with the number gets `opted_out_at` and a reason like `replied "STOP"`; their stage is unchanged. A number that is not a contact is saved as one (named by its number) so later sends skip it. Opting back in is done by editing the contact.
- **Database:** new `campaign_templates` table and a partial index `idx_messages_bulk_contact` on `messages (user_id, contact, created_at)` for bulk messages, both created at startup.

Not covered: the CSV bulk upload does not apply the guardrails (its rows are sent as given, but they do count toward the 7-day cap). Campaigns sent before this phase have no recorded template, so "already got this template" starts from now; the 7-day cap does use past bulk messages.
