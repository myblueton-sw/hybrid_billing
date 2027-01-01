---
type: Design
title: Collector installation and profile failure handling
description: Follow-up to the HYB-574 provider depth audit covering SDK packaging and AWS and OCI identity failures.
status: draft
ticket: HYB-575
updated: 2027-01-02
---

# Collector installation and profile failure handling

[HYB-575](https://linear.app/myblueton/issue/HYB-575) carries forward the reviewed correction from bcc70eb0 after PR 1003 merged at 7134cab8. The only integration conflicts concerned wiki ticket metadata.

The [depth audit](../HYB-574/provider-depth.md) identified two causes. The standard worker requirements omit nine distributions for eight providers. AWS and OCI SDK profile exceptions escape the source adapter (first_read_sources.py lines 185–191 and 243–258) and reach the generic worker fallback (schedule.py lines 378–387). Root owns the service requirements, adapter, focused regression tests, existing schedule label translations, onboarding and wiki. Independent review covers the failure boundary and terminology. Include the tested packages, map only known local profile and credential configuration failures to the existing identity hold and retain scope checks, transport failures, retry stops and billing exclusions. Show AWS and OCI profile guidance without credential values. Verify clean installation, SDK symbols, offline failures, schedule and console suites. Live reads require an identified installation and approved targets, windows and query budgets. Record only aggregate outcomes without identifiers.

## Integration with PR 1005

On 2027-01-02 the main branch already had a full [worker requirements file](../../../tools/focus-provider-requirements.txt) and shared storage error handling. Retain one set of SDK pins and keep the base console installation separate. Use the shared handler for malformed AWS configuration and check for missing OCI tenancy or region before scope comparison. Retain manual activation and automatic startup coverage. Recheck the combined suites and both installation paths.

## Demo rehearsal on ccd21747

Root will run the private installation path in a disposable local demo with synthetic account approvals, a new administrator, blocked worker sockets and fixture providers. Exercise explicit activation, first collection, status polling, account-specific cost navigation, repeat detection and scheduled checks. Compare persisted receipts and cost classifications. Record only aggregate evidence in this folder. Leave existing installations untouched.
