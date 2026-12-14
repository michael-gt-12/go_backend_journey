# SupportDesk AI — Prompt Evaluation Report

- **Generated:** 2026-12-14T12:49:22Z
- **Provider:** `ollama`
- **Dataset:** `testdata/golden.json` (32 tickets)

## Prompt Comparison

| Prompt | Model | Tickets | Category Accuracy | Priority Accuracy | Invalid JSON Rate | Avg Latency |
| ------ | ----- | ------- | ----------------- | ----------------- | ----------------- | ----------- |
| `v1` | `llama3.2:3b` | 32 | 71.9% (23/32) | 50.0% (16/32) | 0.0% (0/32) | 12075 ms |
| `v2` | `llama3.2:3b` | 32 | 65.6% (21/32) | 46.9% (15/32) | 21.9% (7/32) | 12174 ms |

**Selected prompt:** `v1` (`prompts/triage_v1.txt`)

## Details: `v1`

| Ticket ID | Expected | Got | Reason |
| --------- | -------- | --- | ------ |
| `gold_02` | `technical / urgent` | `technical / high` | label mismatch |
| `gold_03` | `account / high` | `technical / medium` | label mismatch |
| `gold_06` | `account / urgent` | `billing / high` | label mismatch |
| `gold_07` | `billing / high` | `billing / urgent` | label mismatch |
| `gold_08` | `account / high` | `technical / medium` | label mismatch |
| `gold_09` | `other / low` | `account / low` | label mismatch |
| `gold_10` | `feature_request / low` | `feature_request / medium` | label mismatch |
| `gold_14` | `technical / urgent` | `technical / high` | label mismatch |
| `gold_15` | `feature_request / low` | `feature_request / medium` | label mismatch |
| `gold_20` | `account / urgent` | `technical / high` | label mismatch |
| `gold_21` | `feature_request / low` | `feature_request / medium` | label mismatch |
| `gold_23` | `technical / urgent` | `technical / high` | label mismatch |
| `gold_24` | `other / medium` | `feature_request / low` | label mismatch |
| `gold_25` | `account / medium` | `account / low` | label mismatch |
| `gold_26` | `feature_request / low` | `feature_request / medium` | label mismatch |
| `gold_29` | `technical / urgent` | `other / low` | label mismatch |
| `gold_30` | `feature_request / low` | `feature_request / medium` | label mismatch |
| `gold_31` | `other / low` | `feature_request / low` | label mismatch |
| `gold_32` | `account / medium` | `technical / medium` | label mismatch |

## Details: `v2`

| Ticket ID | Expected | Got | Reason |
| --------- | -------- | --- | ------ |
| `gold_01` | `billing / high` | `billing / urgent` | label mismatch |
| `gold_02` | `technical / urgent` | `technical / high` | label mismatch |
| `gold_03` | `account / high` | `account / medium` | label mismatch |
| `gold_06` | `account / urgent` | `account | technical / high` | invalid triage output: invalid category "account | technical" |
| `gold_07` | `billing / high` | `technical | account / urgent` | invalid triage output: invalid category "technical | account" |
| `gold_08` | `account / high` | `account / medium` | label mismatch |
| `gold_12` | `billing / urgent` | `technical / urgent` | label mismatch |
| `gold_14` | `technical / urgent` | `technical / high` | label mismatch |
| `gold_18` | `technical / urgent` | `technical | account | security / urgent` | invalid triage output: invalid category "technical | account | security" |
| `gold_19` | `billing / low` | `account / low` | label mismatch |
| `gold_22` | `billing / high` | `billing | technical / high` | invalid triage output: invalid category "billing | technical" |
| `gold_24` | `other / medium` | `account | feature_request / low` | invalid triage output: invalid category "account | feature_request" |
| `gold_25` | `account / medium` | `account / low` | label mismatch |
| `gold_26` | `feature_request / low` | `technical | feature_request / medium` | invalid triage output: invalid category "technical | feature_request" |
| `gold_27` | `technical / urgent` | `account | technical / urgent` | invalid triage output: invalid category "account | technical" |
| `gold_28` | `billing / high` | `billing / urgent` | label mismatch |
| `gold_29` | `technical / urgent` | `other / low` | label mismatch |
| `gold_30` | `feature_request / low` | `feature_request / medium` | label mismatch |
| `gold_32` | `account / medium` | `technical / high` | label mismatch |
