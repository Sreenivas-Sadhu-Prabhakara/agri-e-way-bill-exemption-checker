# Agri E-Way Bill Exemption Checker

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**: free, open-source software for micro and small businesses in India and the Philippines.

Explainer: https://sreenivas-sadhu-prabhakara.github.io/agri-e-way-bill-exemption-checker/

## What it does

A single Go binary with a local web page. For one consignment of farm goods it answers: **does this movement need a GST e-way bill?**

- You answer a few questions about the trip (date, States, transport, purpose, weighbridge trip, State-notified area) and about each line of goods (which entry of the exemption list it falls under, whether it fits the entry's words as it is now, whether it is pre-packed for retail sale and in what pack size, whether it is de-oiled cake, its value and GST rate).
- The verdict says **needed**, **not needed** or **treat as needed**. It names the Rule 138 clause and the Notification 10/2025 serial number it rests on, shows the consignment value it tested, and lists what it could not check.
- When a bill is needed, it **prepares** the request body of an e-way bill API "generate" call from the checked lines plus the Part A details you add. It never sends it: you submit it through your GSP or API client, or type the same details into the portal. You can then record the number the portal gives you.
- Checks are saved append-only, each with a copy of the list entries and figures it was decided on.

## Who it's for

FPOs, primary co-operatives and agri traders in India moving goods between districts or States, who today guess whether loose grain, packed flour, cattle feed or seed needs a bill.

## The rules it implements

| Rule | What the tool does with it | Source, date read |
|---|---|---|
| CGST Rule 138(1): consignment value "exceeding fifty thousand rupees" | A bill is needed only above the limit (₹50,000.00 is not needed, ₹50,000.01 is). Editable in Settings. | [CBIC, Rule 138](https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter16/rule138_v1.00.html), 28 Dec 2026 |
| Rule 138(1), proviso: principal in one State to a job worker in another, "irrespective of the value" | Needed below the limit, unless a Rule 138(14) clause applies (the sub-rule opens "notwithstanding"). | same |
| Rule 138(1), Explanation 2: value includes CGST, SGST/UTGST, IGST and cess, and "shall exclude the value of exempt supply" where one invoice has both | Exempt lines are left out only when the document also has a taxable or unsettled line. | same |
| Rule 138(3), first proviso: a bill may be generated "even if the value of the consignment is less than fifty thousand rupees" | "Generate one anyway" on a not-needed check. | same |
| Rule 138(3) proviso: up to 50 km inside a State to a transporter's place, Part B may be left blank | Only a warning when no vehicle is given. | same |
| Rule 138(14)(b): non-motorised conveyance | Not needed, whatever the goods. | same |
| Rule 138(14)(d): areas the State has notified under its own Rule 138(14)(d) | Not needed **on your answer only**; the tool holds no State notifications and says so. | same |
| Rule 138(14)(e): goods, other than de-oiled cake, in the exemption Schedule | Not needed when every line is exempt and excused; de-oiled cake is never excused. The rule's text still names Notification 2/2017; the tool reads it as 10/2025 from 22 Sep 2025, which no official source checked here confirms. | same; reading per law_check of 22 Dec 2026 |
| Rule 138(14)(n): up to 20 km to a weighbridge and back, with a Rule 55 delivery challan | Not needed; 21 km is not. Editable. | same |
| Rule 138A(1)(a): carry the invoice, bill of supply or delivery challan | Told to the user on every verdict. | [CBIC, Rule 138A](https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter16/rule138a_v1.00.html), 28 Dec 2026 |
| Notification 10/2025-Central Tax (Rate), 17 Sep 2025, in force 22 Sep 2025, Schedule: 108 agri serial numbers seeded (live animals, fish, dairy, eggs, honey, plants, vegetables, fruit, seeds, coffee, tea, spices, cereals, flours, oilseeds of seed quality, fodder, jaggery, feeds, manure, silk, wool, jute, coir, hand tools) | Each line is read against the entry's own words. Every seeded entry starts **unconfirmed** and cannot clear a movement until you confirm it against the notification. | [taxguru.in reproduction](https://taxguru.in/goods-and-service-tax/gst-exemption-list-updated-key-goods-tax-free-wef-22nd-sep-2.html), 28 Dec 2026 (not the Gazette) |
| Notification 10/2025, Explanation (ii): "pre-packaged and labelled" = for retail sale, not more than 25 kg or 25 litre, pre-packed under the Legal Metrology Act 2009 with its declarations | The test is the pack, not the brand: exactly 25 kg is pre-packaged; 25.001 kg is not. Editable. | same |
| S.No. 87A, psyllium seed (isabgol) 1211 90 13, inserted by Notification 03/2026-CT(Rate) of 27 Oct 2026, in force 1 Nov 2026 | Seeded from 1 Nov 2026; the entry's exact wording was not seen. | [Dhruva Advisors, 57th GST Council note](https://www.dhruvaadvisors.com/wp-content/uploads/2026/11/57th-GST-Council-Meeting.pdf), 28 Dec 2026 |
| GST rates from 22 Sep 2025, Notification 9/2025-CT(Rate): 0, 5, 18, 40, with 3, 1.5 and 0.25 for special goods | Only these rates are accepted after that date; 12% and 28% only when you tick that you checked the HSN still carries them. Before 22 Sep 2025 the old slabs are accepted. | law_check of 22 Dec 2026 ([summary](https://www.simpletaxindia.net/2026/12/next-gen-gst-20-december-2026-process.html)) |
| Portal: refuses a document older than 180 days | Blocks preparing the request. Editable; check current rules. | law_check ([busy.in](https://busy.in/business-updates/e-way-bill-changes-2026-gstn-puts-august-updates-on-hold/)) |
| E-way bill number: 12 digits, 14 from 1 Jan 2027 | Stored as text; 12 or 14 digits accepted on any date. | law_check ([taxgst.in](https://taxgst.in/e-way-bill-number-change-january-2027/), one agent only) |
| NIC e-way bill API "generate" request fields | This tool's own reading, shared with Open MSME's e-way bill bulk generator (MSME-147). **Not checked against the current NIC schema.** The layout lives only in `internal/agriewb/payload.go`. | not verified |

State limits for movement **inside** a State are not shipped: they were not collected. Set yours under Settings with its source; until then a check inside a State uses ₹50,000 and says so on the verdict.

## How it avoids a wrong or falsely reassuring answer

1. **Pre-packaged test misread.** The question is about the pack (retail, Legal Metrology declarations, not more than 25 kg or 25 litre), never the brand; a quantity with a fourth decimal is refused, not rounded. "Not sure" is never exempt. *Tests: `TestPrepackBoundary`.*
2. **An exemption from data nobody checked, or not in force that day.** Seeded entries start unconfirmed and are counted as taxable until confirmed; dates before 22 Sep 2025 (Notification 2/2017, not held) and entries out of force are "not settled"; goods not in the list say "not in this tool's data", never "taxable" or "exempt"; an unknown entry key is refused. Any verdict resting on an unconfirmed entry is stamped DRAFT. *Tests: `TestUnconfirmedAndOutOfForce`, `TestNotInData`, `TestSeed`.*
3. **Value arithmetic.** Integer paise, a comma read only as a thousands separator (1,00,000 or 100,000; "24,5" is refused, never read as 245), tax per line rounded half up to the paisa, "exceeding" is strict, exempt lines left out only on a mixed document, an unset State limit shown as a caveat. *Tests: `TestValueThreshold`, `TestStateLimit`, `TestINR`, `TestCommaOnlyAsThousands`.*
4. **Overrides that cut the other way.** De-oiled cake is never excused; "de-oiled rice bran" and "cotton seed oil cake" are treated as possibly de-oiled cake; inter-State job work needs a bill below the limit. An unsettled line is resolved three ways (taxable, exempt and excused, exempt and not excused) and "not needed" is given only if no settlement could need a bill: a firm de-oiled cake line beside an unsettled one cannot hide behind the mixed-document exclusion. *Tests: `TestOverrides`, `TestOpenLineCannotHideCake`.*
5. **"Prepared" shown as "generated".** The tool never contacts NIC; the history says "prepared (nothing was sent)" and an e-way bill number is only ever one you typed in, after a request was prepared. Future documents, documents older than 180 days, GSTINs from the wrong State or with a wrong check character are refused. "Today" is the India date taken by the server at the moment of the request. *Tests: `TestPrepareRequest`, `TestPrepareRefusesWhatIsNotNeeded`, `TestRecordEWB`, `TestServerFlow`.*
6. **A later correction rewriting an old answer.** Saved checks cannot be edited or deleted and carry a copy of the entries and figures used. Correcting an entry bumps its version, clears its confirmation, and first names the saved checks decided on the old wording. *Tests: `TestEntryCorrectionNamesOldChecks`, `TestEntryCorrectionDryRun`.*

A damaged, emptied or list-less data file, or one with an exemption entry the engine cannot read or holds twice, is refused at start-up, never opened as empty or half-read (`TestDamagedFile`, `TestDamagedEntryRefused`). A weighbridge distance is taken in whole kilometres only (20.5 km is refused, not cut to 20).

## Install and run

Go 1.25+, standard library only.

```sh
go build -o agri-e-way-bill-exemption-checker .
./agri-e-way-bill-exemption-checker                         # http://127.0.0.1:8080/
./agri-e-way-bill-exemption-checker -addr 127.0.0.1:8453 -data ~/ewb-checks.json
go test ./...
```

First open **Exemption list**, find the entries for the goods you trade, compare each with the notification itself, and confirm it with a note of what you compared it with. Then check movements.

Layout: `main.go` (flags), `server.go` (JSON API and embedded `web/`), `store.go` (one JSON file, atomic write), `internal/agriewb/` (all rules, pure and tested; `seed.json` is the starting list), `docs/` (Pages explainer).

**Your data.** One JSON file at the `-data` path, mode 0600: readable by your own user account (and an administrator of the machine), nobody else. It holds GSTINs, names, addresses and trade values. Nothing leaves the machine. The downloaded request is named `ewb-request-check-<n>.json`, with no GSTIN or name in the file name.

## Scope and accuracy: what it does NOT do

- **It does not generate e-way bills.** The catalog idea was to call the NIC API. That needs GSP or direct-API registration, whitelisted IPs and the taxpayer's credentials; Open MSME tools make no outbound calls and hold no credentials. It prepares the request; you submit it.
- **The starting list is not the Gazette.** It is copied from a published reproduction, with S.No. 87A from a summary. Amendments to Notification 10/2025 other than 87A were not checked. Only agri-relevant serial numbers are seeded; add others yourself.
- **It does not classify goods.** You choose the entry and say whether the goods fit its words. A wrong choice gives a wrong answer. HSN rates are not looked up: use the [HSN/SAC GST rate finder](https://sreenivas-sadhu-prabhakara.github.io/offline-hsn-sac-gst-rate-finder/).
- **Not handled:** State intra-State limits (you set them), the State-notified areas of Rule 138(14)(d) (your answer only), handicraft movement by persons exempt from registration, movement by unregistered persons, bill-to/ship-to and dispatch-from transactions, imports and exports, Annexure goods and the other Rule 138(14) clauses (customs, Nepal/Bhutan transit, defence, empty containers and cylinders, Schedule III), whether handloom fabric other than khadi is exempt, the parallel IGST exemption notification, validity, Part B updates and extensions (see the [E-Way Bill Bulk Generator & Expiry Guard](https://sreenivas-sadhu-prabhakara.github.io/e-way-bill-bulk-generator-expiry/)), penalties and detention.
- **Tax rounding** is per line, half up to the paisa, as most invoices do; if your invoice rounds differently and the value is within paise of the limit, use your invoice's figures.
- Not legal advice. It does not make anyone compliant. The notified rule wins over anything here.

## Licence

MIT. See [LICENSE](LICENSE).
