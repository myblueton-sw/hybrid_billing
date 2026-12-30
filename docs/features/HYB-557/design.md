---
type: Design
title: Find an issued invoice
description: Local invoice search and keyboard selection for the customer portal.
status: draft
ticket: HYB-557
updated: 2026-12-30
---

# Find an issued invoice

The owner requested usability improvements as part of the HYB-545 integration on 2026-12-30. Root owns implementation, technical writing and verification on mac_mini. The C01 overview and C02 document history share [CustomerInvoices](../../../apps/console/src/modules/customer-portal/pages/workspace/CustomerInvoices.tsx). The existing picker requires scanning every invoice. Keep the selected detail until an explicit choice. Keep the server's authorization, statement and replacement rules. Do not recompute money or send search terms to the server.

Claude CLI ui-designer reviewed the six current synthetic renders on bf56aab7 and proposed an inline, labelled filter inside the existing list with a result count, explicit clear button and retained focus. Preserve the mobile disclosure and full-width layout. Use the [GOV.UK text input](https://design-system.service.gov.uk/components/text-input/) visible label and [button](https://design-system.service.gov.uk/components/button/) text action patterns consulted on 2026-12-30. Use local IBM Plex and neutral control borders in place of external brand styles.

Use the existing invoice number and billing month concepts in Korean, English and Arabic. Match literal substrings with normalized digit sets. The count covers authorized visible invoices only. Search does not change period, tax jurisdiction, language or document state. Native-language and owner screen acceptance remain open.
