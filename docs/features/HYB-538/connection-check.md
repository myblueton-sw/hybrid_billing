---
type: VerificationRecord
title: Simulated FOCUS connections across 21 providers
description: All 21 profiles passed the sample connection checks. Nineteen supplied billed costs, one supplied usage and one supplied estimates.
status: draft
ticket: HYB-538
updated: 2027-01-02
---

# Simulated FOCUS connections

On 2027-01-02, root checked the [profile catalog](../../../modules/focus_import/charge_profiles.json) and [demo profiles](../../../apps/api/demoload/focus_profiles.go) at `ccd21747` for [HYB-538](https://linear.app/myblueton/issue/HYB-538). The Korean setup directory listed the same 21 providers. The sample API and browser ran on mac_mini with isolated storage. All amounts below are synthetic USD for February 2026. The original February ledger stayed open.

## Connection and cost results

PASS in Chromium 153 at 1440 × 1000. Open each profile, check for a guide link, switch between the two sample accounts, then pause and resume the first account in collection management. Open the cost explorer and select each account and each month from November 2025 through February 2026. Follow the monthly settlement cost link from the second account in February. The last column shows what that page accepted.

| Provider | Collection | Profile cadence | First account | Second account | Settlement input |
| --- | --- | --- | ---: | ---: | ---: |
| Cloudflare | API | daily | 45150.84 | 15050.28 | 15050.28 |
| CoreWeave | API | hourly | Usage only | Usage only | Excluded |
| Grafana Cloud | API | daily | 10217.20 | 3649.00 | 3649.00 |
| IBM Cloud | API | daily | 7363.60 | 21354.44 | 21354.44 |
| Magalu Cloud | API | daily | 11991.68 | 27730.76 | 27730.76 |
| Vercel | API | daily | 40508.00 | 25707.00 | 25707.00 |
| MongoDB Atlas | Report | daily | 4260.72 | 9231.56 | 9231.56 |
| Pinecone | Report | daily | 22779.60 | 31891.44 | 31891.44 |
| Redis Cloud | Report | daily | 17615.24 | 2297.64 | 2297.64 |
| AWS | Object storage | 15m | 710.12 | 22723.84 | 22723.84 |
| Microsoft Azure | Object storage | hourly | 17042.88 | 7811.32 | 7811.32 |
| Oracle Cloud (OCI) | Object storage | 6h | 21169.12 | 6048.32 | 6048.32 |
| Alibaba Cloud | Object storage | daily | 12782.16 | 4970.84 | 4970.84 |
| Huawei Cloud | Object storage | daily | 19060.08 | 6597.72 | 6597.72 |
| Nebius | Object storage | hourly | 11291.40 | 3011.04 | 3011.04 |
| OVHcloud | Object storage | daily | 14364.76 | 25705.36 | 25705.36 |
| STACKIT | Object storage | daily | 29997.24 | 16921.52 | 16921.52 |
| Tencent Cloud | Object storage | daily | 20855.88 | 31670.04 | 31670.04 |
| Google Cloud | Query | hourly | 22623.80 | 12406.60 | 12406.60 |
| Snowflake | Query | daily | 27689.76 | 15383.20 | 15383.20 |
| Databricks | Query | daily | 17999.00 estimate | 8639.52 estimate | Excluded |

PASS. The 42 schedules each had four months of results. After resuming, each first account advanced its attempt count. All schedules returned to `unchanged` with zero failures. Report jobs passed through `report_pending`. The store retained 168 receipts.

PASS. Grouping the 10,080 archived sample rows by billing account and month and summing `BilledCost` with decimal arithmetic reproduced the displayed totals for 152 billed and eight estimated account-months. The eight CoreWeave account-months contained usage with no billed cost. Service rows matched the stored cost inputs. The settlement page excluded both usage-only and estimated data.

## Adapter checks

PASS. The scoped mocked connection and response tests passed all 93 cases. The worker environment supplied the optional provider libraries.

```sh
python -B -m pytest -p no:cacheprovider -q --tb=short \
  tests/focus_import/test_scheduled_connections.py::test_connect_and_schedule \
  tests/focus_import/test_direct_contracts.py \
  tests/focus_import/test_object_contracts.py \
  tests/focus_import/test_report_query_contracts.py --junitxml=../qa80/contracts.xml
```

## Limits

UNVERIFIED for new live credentials, remote permissions, production delivery intervals and live prices. The browser used seeded connections and accelerated sample schedules. The guide check covered link presence only. An existing AWS schedule independently reported success on a read-only status check. No new credentials were supplied, no month was closed and no invoices were issued.
