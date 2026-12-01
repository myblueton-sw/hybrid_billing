export type NormalizeCommand =
  | "normalization.mapping_declare" | "normalization.mapping_adopt_propose" | "normalization.mapping_adopt_approve" | "normalization.mapping_adopt_withdraw"
  | "normalization.normalization_run" | "normalization.normalization_close" | "normalization.normalization_abandon" | "normalization.normalization_discard"
  | "normalization.normalized_run_replace_propose" | "normalization.normalized_run_replace_approve" | "normalization.normalized_run_replace_withdraw"
  | "normalization.source_role_grant" | "normalization.source_role_withdraw";
