# SupportDesk AI — Prompt Evaluation Report

- **Generated:** 2026-12-14T12:00:57Z
- **Provider:** `gemini`
- **Dataset:** `testdata/golden.json` (32 tickets)

## Prompt Comparison

| Prompt | Model | Tickets | Category Accuracy | Priority Accuracy | Invalid JSON Rate | Avg Latency |
| ------ | ----- | ------- | ----------------- | ----------------- | ----------------- | ----------- |
| `v1` | `gemini-3.5-flash-lite` | 32 | 90.6% (29/32) | 78.1% (25/32) | 3.1% (1/32) | 5964 ms |
| `v2` | `gemini-3.5-flash-lite` | 32 | 93.8% (30/32) | 87.5% (28/32) | 3.1% (1/32) | 5958 ms |

**Selected prompt:** `v2` (`prompts/triage_v2.txt`)

## Details: `v1`

| Ticket ID | Expected | Got | Reason |
| --------- | -------- | --- | ------ |
| `gold_07` | `billing / high` | `billing / urgent` | label mismatch |
| `gold_08` | `account / high` | `account / medium` | label mismatch |
| `gold_11` | `billing / medium` | `billing / ` | invalid triage output: invalid priority "" |
| `gold_14` | `technical / urgent` | `technical / high` | label mismatch |
| `gold_20` | `account / urgent` | `technical / urgent` | label mismatch |
| `gold_24` | `other / medium` | `other / low` | label mismatch |
| `gold_25` | `account / medium` | `account / low` | label mismatch |
| `gold_32` | `account / medium` | `technical / high` | label mismatch |

## Details: `v2`

| Ticket ID | Expected | Got | Reason |
| --------- | -------- | --- | ------ |
| `gold_13` | `technical / medium` | `technical / low` | label mismatch |
| `gold_22` | `billing / high` | `technical / high` | label mismatch |
| `gold_24` | `other / medium` | `other / low` | label mismatch |
| `gold_25` | `account / medium` | `account / low` | label mismatch |
| `gold_32` | `account / medium` | `account / ` | invalid triage output: invalid priority "" |
