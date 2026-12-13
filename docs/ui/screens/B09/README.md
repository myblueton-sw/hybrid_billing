# B09 approval inbox and result evidence

B09 `/approvals` shows three tabs: Pending, Decided and History. The legacy keys still resolve: `drafts` and `recognition` open under Pending, `results` and `delegation` open under History, and a note names the narrower view. The HYB-513 section of the [specification](spec.md) describes the live inbox, the charge-explanation split pane and bulk approval. The section is built on the approval-review read and the existing `financial_charge.prepare` and `financial_charge.approve` commands.

The [HB-110 candidate design](../../../features/HB-110/approvals.md) and [verification](../../../features/HB-110/verification.md) remain the record for the earlier evidence card, filters and error behaviour. Sample requests from the server's sample data carry a "Sample" tag and can be hidden with "Show live requests only". Automated checks and rendered screenshots are not owner screen acceptance.
