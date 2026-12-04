package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/accesschange"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	holdAllow          = "allow"
	holdRefuse         = "refuse"
	holdRoleDecrease   = "role_decrease"
	holdRevokeApproval = "revoke_approval"
	holdPerCommand     = "per_command"
	holdNoInvitations  = "allow_without_invitations"
	holdResetLinkOnly  = "reset_link_only"
	holdPeriodDecrease = "period_decrease"
)

type holdRule struct {
	rule   string
	reason string
}

const (
	reasonReduce   = "reduces access"
	reasonPending  = "withdraws or ends a pending proposal"
	reasonStop     = "stops a harmful or outbound effect"
	reasonPlace    = "places a hold"
	reasonIncrease = "adds or restores access"
	reasonChange   = "changes the installation, delivery, organization or business state"
	reasonTrust    = "the trust workflow is frozen until restart"
)

var holdTable = map[string]holdRule{
	"issuance_setup.propose_configuration":          {holdRefuse, reasonChange},
	"issuance_setup.confirm_configuration":          {holdRefuse, reasonChange},
	"issuance_setup.record_term":                    {holdRefuse, reasonChange},
	"issuance_setup.approve_term":                   {holdRefuse, reasonChange},
	"issuance_setup.bind_term":                      {holdRefuse, reasonChange},
	"issuance_setup.approve_term_binding":           {holdRefuse, reasonChange},
	"issuance_setup.propose_protected_rules":        {holdRefuse, reasonChange},
	"issuance_setup.confirm_protected_rules":        {holdRefuse, reasonChange},
	"issuance_setup.register_channel":               {holdRefuse, reasonChange},
	"issuance_setup.admit_channel":                  {holdRefuse, reasonChange},
	"issuance_setup.request_change":                 {holdRefuse, reasonChange},
	"issuance_setup.verify_change":                  {holdRefuse, reasonChange},
	"issuance_setup.decide_change":                  {holdRefuse, reasonChange},
	"issuance_setup.attest_channel_registration":    {holdRefuse, reasonChange},
	"issuance_setup.withdraw_channel_registration":  {holdRefuse, reasonChange},
	"issuance_setup.attest_channel_admission":       {holdRefuse, reasonChange},
	"issuance_setup.withdraw_channel_admission":     {holdRefuse, reasonChange},
	"issuance_setup.attest_change_instruction":      {holdRefuse, reasonChange},
	"issuance_setup.withdraw_change_instruction":    {holdRefuse, reasonChange},
	"issuance_setup.attest_change_verification":     {holdRefuse, reasonChange},
	"issuance_setup.withdraw_change_verification":   {holdRefuse, reasonChange},
	"issuance_draft.submit":                         {holdRefuse, reasonChange},
	"issuance_draft.prepare_approval":               {holdRefuse, reasonChange},
	"issuance_draft.approve":                        {holdRefuse, reasonChange},
	"result_evidence.propose":                       {holdRefuse, reasonChange},
	"result_evidence.confirm":                       {holdRefuse, reasonChange},
	"result_evidence.revoke":                        {holdAllow, reasonReduce},
	"erp_result.apply":                              {holdRefuse, reasonChange},
	"document_evidence.propose":                     {holdRefuse, reasonChange},
	"document_evidence.confirm":                     {holdRefuse, reasonChange},
	"document_evidence.revoke":                      {holdAllow, reasonReduce},
	"erp_preparation.prepare":                       {holdRefuse, reasonChange},
	"erp_final.request":                             {holdRefuse, reasonIncrease},
	"erp_final.approve":                             {holdRefuse, reasonIncrease},
	"erp_final.reject":                              {holdAllow, reasonReduce},
	"financial_charge.request":                      {holdRefuse, reasonIncrease},
	"financial_charge.approve":                      {holdRefuse, reasonIncrease},
	"financial_charge.reject":                       {holdAllow, reasonReduce},
	"issuance_protected_authority.propose_console":  {holdRefuse, reasonChange},
	"issuance_protected_authority.propose_human":    {holdRefuse, reasonChange},
	"issuance_protected_authority.approve":          {holdRefuse, reasonChange},
	"issuance_protected_authority.reject":           {holdAllow, reasonPending},
	"issuance_protected_authority.withdraw":         {holdAllow, reasonPending},
	"issuance_term_authority.propose_console":       {holdRefuse, reasonChange},
	"issuance_term_authority.propose_human":         {holdRefuse, reasonChange},
	"issuance_term_authority.approve":               {holdRefuse, reasonChange},
	"issuance_term_authority.reject":                {holdAllow, reasonPending},
	"issuance_term_authority.withdraw":              {holdAllow, reasonPending},
	"issuance_draft_authority.propose_console":      {holdRefuse, reasonChange},
	"issuance_draft_authority.propose_human":        {holdRefuse, reasonChange},
	"issuance_draft_authority.approve":              {holdRefuse, reasonChange},
	"issuance_draft_authority.reject":               {holdAllow, reasonPending},
	"issuance_draft_authority.withdraw":             {holdAllow, reasonPending},
	"result_authority.propose_console":              {holdRefuse, reasonChange},
	"result_authority.propose_human":                {holdRefuse, reasonChange},
	"result_authority.approve":                      {holdRefuse, reasonChange},
	"result_authority.reject":                       {holdAllow, reasonPending},
	"result_authority.withdraw":                     {holdAllow, reasonPending},
	"document_authority.propose_console":            {holdRefuse, reasonChange},
	"document_authority.propose_human":              {holdRefuse, reasonChange},
	"document_authority.approve":                    {holdRefuse, reasonChange},
	"document_authority.reject":                     {holdAllow, reasonPending},
	"document_authority.withdraw":                   {holdAllow, reasonPending},
	"financial_request_permission.propose_console":  {holdRefuse, reasonChange},
	"financial_request_permission.propose_human":    {holdRefuse, reasonChange},
	"financial_request_permission.approve":          {holdRefuse, reasonChange},
	"financial_request_permission.reject":           {holdAllow, reasonPending},
	"financial_request_permission.withdraw":         {holdAllow, reasonPending},
	"erp_final_permission.propose":                  {holdRefuse, reasonChange},
	"erp_final_permission.approve":                  {holdRefuse, reasonChange},
	"erp_final_permission.reject":                   {holdAllow, reasonPending},
	"erp_final_permission.withdraw":                 {holdAllow, reasonPending},
	"erp_final_request_permission.propose_console":  {holdRefuse, reasonChange},
	"erp_final_request_permission.propose_human":    {holdRefuse, reasonChange},
	"erp_final_request_permission.approve":          {holdRefuse, reasonChange},
	"erp_final_request_permission.reject":           {holdAllow, reasonPending},
	"erp_final_request_permission.withdraw":         {holdAllow, reasonPending},
	"financial_permission.propose":                  {holdRefuse, reasonChange},
	"financial_permission.approve":                  {holdRefuse, reasonChange},
	"financial_permission.reject":                   {holdAllow, reasonPending},
	"financial_permission.withdraw":                 {holdAllow, reasonPending},
	"financial_authority.propose":                   {holdRefuse, reasonChange},
	"financial_authority.confirm":                   {holdRefuse, reasonChange},
	"financial_authority.revoke":                    {holdAllow, reasonReduce},
	"erp_final_authority.propose":                   {holdRefuse, reasonChange},
	"erp_final_authority.confirm":                   {holdRefuse, reasonChange},
	"erp_final_authority.revoke":                    {holdAllow, reasonReduce},
	"erp_final_policy.propose":                      {holdRefuse, reasonChange},
	"erp_final_policy.confirm":                      {holdRefuse, reasonChange},
	"financial_policy.propose":                      {holdRefuse, reasonChange},
	"financial_policy.confirm":                      {holdRefuse, reasonChange},
	"pricing_policy.capture":                        {holdRefuse, reasonChange},
	"pricing_policy.propose":                        {holdRefuse, reasonChange},
	"pricing_policy.approve":                        {holdRefuse, reasonChange},
	"pricing_policy.revoke":                         {holdAllow, reasonReduce},
	"pricing_authority.propose_console":             {holdRefuse, reasonIncrease},
	"pricing_authority.propose_human":               {holdRefuse, reasonIncrease},
	"pricing_authority.approve":                     {holdRefuse, reasonIncrease},
	"pricing_authority.reject":                      {holdAllow, reasonPending},
	"pricing_authority.withdraw":                    {holdAllow, reasonPending},
	"input.confirm_publish":                         {holdRefuse, reasonIncrease},
	"input.reject":                                  {holdAllow, reasonPending},
	"input_authority.propose_console":               {holdRefuse, reasonIncrease},
	"input_authority.propose_human":                 {holdRefuse, reasonIncrease},
	"input_authority.approve":                       {holdRefuse, reasonIncrease},
	"input_authority.reject":                        {holdAllow, reasonPending},
	"input_authority.withdraw":                      {holdAllow, reasonPending},
	"identity.suspend_user":                         {holdAllow, reasonReduce},
	"identity.suspend_membership":                   {holdAllow, reasonReduce},
	"identity.depart_user":                          {holdAllow, reasonReduce},
	"identity.remove_membership":                    {holdAllow, reasonReduce},
	"identity.change_role":                          {holdRoleDecrease, "a change that neither promotes to administrator nor lengthens or removes the role end reduces access; anything else is an increase"},
	"identity.set_role_period":                      {holdPeriodDecrease, "a shorter role period reduces access; a longer, removed or restoring period is an increase"},
	"bulk_revocation.execute":                       {holdAllow, reasonReduce},
	"bulk_revocation.add_targets":                   {holdAllow, "stages a reduction and changes no access"},
	"bulk_revocation.add_target_list":               {holdAllow, "stages a reduction and changes no access"},
	"bulk_revocation.prepare":                       {holdAllow, "freezes a reduction and changes no access"},
	"bulk_revocation.remove_targets":                {holdAllow, "narrows a staged reduction and changes no access"},
	"bulk_revocation.discard":                       {holdAllow, reasonPending},
	"target_list.fix":                               {holdAllow, "fixes a read-only list of targets and changes no access"},
	"target_list.exclude":                           {holdAllow, "narrows a fixed target list and changes no access"},
	"target_list.include":                           {holdAllow, "restores targets within a fixed target list and changes no access"},
	"target_list.discard":                           {holdAllow, reasonPending},
	"identity.revoke_invitation":                    {holdAllow, reasonReduce},
	"identity.create_user":                          {holdRefuse, reasonIncrease},
	"identity.invite":                               {holdRefuse, reasonIncrease},
	"identity.reinstate_user":                       {holdRefuse, reasonIncrease},
	"identity.reinstate_membership":                 {holdRefuse, reasonIncrease},
	"identity.issue_set_link":                       {holdRefuse, "issues a credential path"},
	"identity.issue_reset_link":                     {holdRefuse, "issues a credential path"},
	"access.request_revoke":                         {holdAllow, reasonReduce},
	"access.revoke_delegation":                      {holdAllow, reasonReduce},
	"access.approve_request":                        {holdRevokeApproval, "approving a revoke reduces access; approving an addition is an increase"},
	"access.reject_request":                         {holdAllow, reasonPending},
	"access.withdraw_request":                       {holdAllow, reasonPending},
	"access.request_grant":                          {holdRefuse, reasonIncrease},
	"service.suspend":                               {holdAllow, reasonReduce},
	"service.retire":                                {holdAllow, reasonReduce},
	"service.revoke_credential":                     {holdAllow, reasonReduce},
	"service.declare":                               {holdRefuse, reasonChange},
	"service.create":                                {holdRefuse, reasonIncrease},
	"service.reinstate":                             {holdRefuse, reasonIncrease},
	"service.issue_credential":                      {holdRefuse, reasonIncrease},
	"service.rotate_credential":                     {holdRefuse, reasonIncrease},
	"recovery.lock":                                 {holdAllow, reasonStop},
	"recovery.withdraw":                             {holdAllow, reasonPending},
	"recovery.approve":                              {holdRefuse, "could lift containment"},
	"recovery.propose_unlock":                       {holdRefuse, "could lift containment"},
	"retention.place_hold":                          {holdAllow, reasonPlace},
	"retention.stop_run":                            {holdAllow, reasonStop},
	"retention.withdraw":                            {holdAllow, reasonPending},
	"retention.approve":                             {holdRefuse, "could release a hold or start deletion"},
	"retention.propose_policy":                      {holdRefuse, "could release a hold or start deletion"},
	"retention.propose_release":                     {holdRefuse, "could release a hold or start deletion"},
	"integrations.plugin_stop":                      {holdAllow, reasonStop},
	"integrations.plugin_disable":                   {holdAllow, reasonStop},
	"integrations.subscription_pause":               {holdAllow, reasonStop},
	"integrations.subscription_revoke":              {holdAllow, reasonStop},
	"integrations.destination_stop":                 {holdAllow, reasonStop},
	"integrations.destination_revoke":               {holdAllow, reasonStop},
	"integrations.event_type_revoke":                {holdAllow, reasonStop},
	"integrations.event_source_unbind":              {holdAllow, reasonStop},
	"integrations.event_source_bind":                {holdRefuse, reasonChange},
	"integrations.event_source_approve":             {holdRefuse, reasonChange},
	"jobs.cancel":                                   {holdAllow, reasonStop},
	"jobs.resolution_propose":                       {holdRefuse, reasonChange},
	"jobs.resolution_approve":                       {holdRefuse, reasonChange},
	"integrations.plugin_withdraw":                  {holdAllow, reasonPending},
	"integrations.subscription_withdraw":            {holdAllow, reasonPending},
	"integrations.subscription_withdraw_resume":     {holdAllow, reasonPending},
	"integrations.letter_withdraw_redeliver":        {holdAllow, reasonPending},
	"integrations.letter_withdraw_dismiss":          {holdAllow, reasonPending},
	"integrations.redelivery_reapprove":             {holdRefuse, reasonChange},
	"integrations.plugin_propose":                   {holdRefuse, reasonChange},
	"integrations.plugin_approve":                   {holdRefuse, reasonChange},
	"integrations.subscription_propose":             {holdRefuse, reasonChange},
	"integrations.subscription_approve":             {holdRefuse, reasonChange},
	"integrations.destination_propose":              {holdRefuse, reasonChange},
	"integrations.destination_approve":              {holdRefuse, reasonChange},
	"integrations.subscription_request_resume":      {holdRefuse, reasonChange},
	"integrations.subscription_approve_resume":      {holdRefuse, reasonChange},
	"integrations.letter_request_redeliver":         {holdRefuse, reasonChange},
	"integrations.letter_approve_redeliver":         {holdRefuse, reasonChange},
	"integrations.letter_request_dismiss":           {holdRefuse, reasonChange},
	"integrations.letter_approve_dismiss":           {holdRefuse, reasonChange},
	"installation.withdraw":                         {holdAllow, reasonPending},
	"installation.approve":                          {holdRefuse, reasonChange},
	"installation.propose_plan":                     {holdRefuse, reasonChange},
	"relationship.discard":                          {holdAllow, reasonPending},
	"relationship.propose":                          {holdRefuse, reasonChange},
	"relationship.activate":                         {holdRefuse, reasonChange},
	"view_group.discard_draft":                      {holdAllow, reasonPending},
	"view_group.draft":                              {holdRefuse, reasonChange},
	"view_group.edit":                               {holdRefuse, reasonChange},
	"view_group.propose":                            {holdRefuse, reasonChange},
	"contract.suspend":                              {holdRefuse, reasonChange},
	"contract.resume":                               {holdRefuse, reasonChange},
	"contract.renew":                                {holdRefuse, reasonChange},
	"contract.end":                                  {holdRefuse, reasonChange},
	"contract.withdraw":                             {holdRefuse, reasonChange},
	"contract.evidence":                             {holdRefuse, reasonChange},
	"contract.settle":                               {holdRefuse, reasonChange},
	"contract.reopen":                               {holdRefuse, reasonChange},
	"contract.terms_propose":                        {holdRefuse, reasonChange},
	"contract.terms_approve":                        {holdRefuse, reasonChange},
	"contract.terms_withdraw":                       {holdAllow, reasonPending},
	"contract.start_propose":                        {holdRefuse, reasonChange},
	"contract.start_approve":                        {holdRefuse, reasonChange},
	"contract.start_withdraw":                       {holdAllow, reasonPending},
	"contract.void":                                 {holdRefuse, reasonChange},
	"contract.change_propose":                       {holdRefuse, reasonChange},
	"contract.change_approve":                       {holdRefuse, reasonChange},
	"contract.change_withdraw":                      {holdAllow, reasonPending},
	"contract.policy_propose":                       {holdRefuse, reasonChange},
	"contract.policy_approve":                       {holdRefuse, reasonChange},
	"contract.policy_withdraw":                      {holdAllow, reasonPending},
	"release_evidence.withdraw":                     {holdAllow, reasonPending},
	"release_evidence.approve":                      {holdRefuse, reasonChange},
	"release_evidence.retire_requirement":           {holdRefuse, reasonChange},
	"release_evidence.retire_profile":               {holdRefuse, reasonChange},
	"trust.propose":                                 {holdRefuse, reasonTrust},
	"trust.validate":                                {holdRefuse, reasonTrust},
	"trust.approve":                                 {holdRefuse, reasonTrust},
	"trust.activate":                                {holdRefuse, reasonTrust},
	"trust.reject":                                  {holdRefuse, reasonTrust},
	"trust.cancel":                                  {holdRefuse, reasonTrust},
	"licenses.initialize":                           {holdRefuse, reasonChange},
	"licenses.select_mode":                          {holdRefuse, reasonChange},
	"licenses.register":                             {holdRefuse, reasonChange},
	"licenses.activate":                             {holdRefuse, reasonChange},
	"licenses.propose_key":                          {holdRefuse, reasonChange},
	"licenses.propose_retirement":                   {holdRefuse, reasonChange},
	"licenses.propose_compromise":                   {holdRefuse, reasonChange},
	"licenses.approve_key_change":                   {holdRefuse, reasonChange},
	"licenses.withdraw_key_change":                  {holdAllow, reasonPending},
	"connectors.binding_retire":                     {holdAllow, reasonStop},
	"intake.source_abandon":                         {holdAllow, reasonStop},
	"normalization.mapping_declare":                 {holdRefuse, reasonChange},
	"normalization.mapping_adopt_propose":           {holdRefuse, reasonChange},
	"normalization.mapping_adopt_approve":           {holdRefuse, reasonChange},
	"normalization.mapping_adopt_withdraw":          {holdAllow, reasonPending},
	"normalization.normalization_run":               {holdRefuse, reasonChange},
	"normalization.normalization_close":             {holdRefuse, reasonChange},
	"normalization.normalization_abandon":           {holdAllow, reasonStop},
	"normalization.normalization_discard":           {holdAllow, reasonStop},
	"normalization.normalized_run_replace_propose":  {holdRefuse, reasonChange},
	"normalization.normalized_run_replace_approve":  {holdRefuse, reasonChange},
	"normalization.normalized_run_replace_withdraw": {holdAllow, reasonPending},
	"normalization.source_role_grant":               {holdRefuse, reasonChange},
	"normalization.source_role_withdraw":            {holdAllow, reasonStop},
	"reconciliation.reconciliation_open":            {holdRefuse, reasonChange},
	"reconciliation.reconciliation_line_add":        {holdRefuse, reasonChange},
	"reconciliation.reconciliation_line_check":      {holdRefuse, reasonChange},
	"reconciliation.reconciliation_close":           {holdRefuse, reasonChange},
	"reconciliation.reconciliation_complete":        {holdRefuse, reasonChange},
	"intake.source_upload":                          {holdRefuse, reasonChange},
	"intake.source_reattach":                        {holdRefuse, reasonChange},
	"intake.extraction_verify":                      {holdRefuse, reasonChange},
	"intake.source_publish":                         {holdRefuse, reasonChange},
	"intake.source_retire_propose":                  {holdRefuse, reasonChange},
	"intake.source_retire_approve":                  {holdRefuse, reasonChange},
	"intake.source_revision_withdraw_propose":       {holdRefuse, reasonChange},
	"intake.source_revision_withdraw_approve":       {holdRefuse, reasonChange},
	"connectors.collection_abandon":                 {holdAllow, reasonStop},
	"vmhistory.collection_abandon":                  {holdAllow, reasonStop},
	"vmhistory.void_propose":                        {holdRefuse, reasonChange},
	"vmhistory.void_approve":                        {holdRefuse, reasonChange},
	"vmhistory.void_withdraw":                       {holdAllow, reasonPending},
	"vmhistory.accept_loss_propose":                 {holdRefuse, reasonChange},
	"vmhistory.accept_loss_approve":                 {holdRefuse, reasonChange},
	"vmhistory.accept_loss_withdraw":                {holdAllow, reasonPending},
	"vmhistory.meter_group_propose":                 {holdRefuse, reasonChange},
	"vmhistory.meter_group_approve":                 {holdRefuse, reasonChange},
	"vmhistory.meter_group_withdraw":                {holdAllow, reasonPending},
	"vmhistory.host_scope_propose":                  {holdRefuse, reasonChange},
	"vmhistory.host_scope_approve":                  {holdRefuse, reasonChange},
	"vmhistory.host_scope_withdraw":                 {holdAllow, reasonPending},
	"vmhistory.org_map_propose":                     {holdRefuse, reasonChange},
	"vmhistory.org_map_approve":                     {holdRefuse, reasonChange},
	"vmhistory.org_map_withdraw":                    {holdAllow, reasonPending},
	"vmhistory.aggregate_propose":                   {holdRefuse, reasonChange},
	"vmhistory.aggregate_approve":                   {holdRefuse, reasonChange},
	"vmhistory.aggregate_withdraw":                  {holdAllow, reasonPending},
	"vmhistory.zone_propose":                        {holdRefuse, reasonChange},
	"vmhistory.zone_approve":                        {holdRefuse, reasonChange},
	"vmhistory.zone_withdraw":                       {holdAllow, reasonPending},
	"vmhistory.profile_propose":                     {holdRefuse, reasonChange},
	"vmhistory.profile_approve":                     {holdRefuse, reasonChange},
	"vmhistory.profile_withdraw":                    {holdAllow, reasonPending},
	"vmhistory.statement_seal":                      {holdRefuse, reasonChange},
	"connectors.source_connection_revoke":           {holdAllow, reasonStop},
	"connectors.source_key_retire":                  {holdAllow, reasonStop},
	"connectors.capability_declare":                 {holdRefuse, reasonChange},
	"connectors.binding_propose":                    {holdRefuse, reasonChange},
	"connectors.binding_approve":                    {holdRefuse, reasonChange},
	"connectors.collection_run":                     {holdRefuse, reasonChange},
	"connectors.collection_resume":                  {holdRefuse, reasonChange},
	"connectors.collection_adopt_propose":           {holdRefuse, reasonChange},
	"connectors.collection_adopt_approve":           {holdRefuse, reasonChange},
	"connectors.collection_retire_propose":          {holdRefuse, reasonChange},
	"connectors.collection_retire_approve":          {holdRefuse, reasonChange},
	"connectors.source_revision_correct_propose":    {holdRefuse, reasonChange},
	"connectors.source_revision_correct_approve":    {holdRefuse, reasonChange},
	"connectors.source_connection_propose":          {holdRefuse, reasonChange},
	"connectors.source_connection_approve":          {holdRefuse, reasonChange},
	"connectors.source_key_add":                     {holdRefuse, reasonChange},
	"connectors.source_key_approve":                 {holdRefuse, reasonChange},
	"connectors.collection_hold":                    {holdAllow, reasonPlace},
	"connectors.collection_release":                 {holdRefuse, "could release a hold or start deletion"},
	"preservation.place_hold":                       {holdAllow, reasonPlace},
	"preservation.extend":                           {holdAllow, "lengthens a retention and deletes nothing"},
	"preservation.withdraw":                         {holdAllow, reasonPending},
	"preservation.restrict":                         {holdAllow, "restricts a version to isolated reproduction and lifts nothing"},
	"preservation.record_gap":                       {holdAllow, "records missing evidence and releases nothing"},
	"preservation.close_gap":                        {holdRefuse, reasonChange},
	"preservation.propose_release":                  {holdRefuse, "could release a hold or start deletion"},
	"preservation.purge":                            {holdRefuse, "could release a hold or start deletion"},
	"preservation.delete_artifact":                  {holdRefuse, "could release a hold or start deletion"},
	"preservation.propose_shorten":                  {holdRefuse, "could release a hold or start deletion"},
	"preservation.approve":                          {holdRefuse, "could release a hold or start deletion"},

	"reconciliation.reconciliation_void_propose":        {holdRefuse, reasonChange},
	"reconciliation.reconciliation_void_approve":        {holdRefuse, reasonChange},
	"reconciliation.reconciliation_void_withdraw":       {holdAllow, reasonPending},
	"reconciliation.document_revision_correct_propose":  {holdRefuse, reasonChange},
	"reconciliation.document_revision_correct_approve":  {holdRefuse, reasonChange},
	"reconciliation.document_revision_correct_withdraw": {holdAllow, reasonPending},
	"reconciliation.reconcile_profile_propose":          {holdRefuse, reasonChange},
	"reconciliation.reconcile_profile_approve":          {holdRefuse, reasonChange},
	"reconciliation.reconcile_profile_withdraw":         {holdAllow, reasonPending},
}

var holdRoutes = map[string]holdRule{
	"/api/v1/me/sessions/selections":         {holdAllow, "prepares a read-only own-session snapshot without changing authority"},
	"/api/v1/commands/{command}":             {holdPerCommand, "each command follows the command table"},
	"/api/v1/intake/uploads":                 {holdPerCommand, "runs intake.source_upload through the command table"},
	"/api/v1/intake/artifacts/{id}/reattach": {holdPerCommand, "runs intake.source_reattach through the command table"},
	"/api/v1/me/sessions/end":                {holdAllow, "ends sessions"},
	"/api/v1/me/password":                    {holdAllow, "changes the caller's own password"},
	"/api/v1/me/reauthenticate":              {holdAllow, "password confirmation for the allowed step-up commands"},
	"/api/v1/auth/login":                     {holdNoInvitations, "signs in to existing memberships only, so administrators can read and reduce"},
	"/api/v1/auth/logout":                    {holdAllow, "ends a session"},
	"/api/v1/auth/link":                      {holdAllow, "reads a link without using it"},
	"/api/v1/auth/redeem":                    {holdResetLinkOnly, "a reset link only rotates an existing credential; a set link or activation adds an account"},
}

func (s *Server) held() bool { return s.hold != nil }

func (s *Server) enterHold(reason string) {
	if s.hold == nil {
		s.hold = &trustHold{reason: reason, since: s.clock()}
	}
	s.log.Error("trust_hold_entered", "reason", reason)
}

func (s *Server) holdAllows(command string, call commands.Call, caller identity.Verifier) bool {
	if command == "issuance_setup.terms" || command == "issuance_setup.attestations" || command == "issuance_setup.references" || command == "issuance_setup.protected" || command == "issuance_setup.protected_channels" || command == "issuance_setup.protected_changes" || command == "issuance_setup.action" || command == "issuance_setup.options" || command == "issuance_setup.configurations" || command == "issuance_setup.context" || command == "issuance_draft.list" || command == "issuance_draft.inspect" || command == "issuance_draft.context" {
		return true
	}
	if command == "result_authority.history" || command == "result_authority.context" || command == "issuance_protected_authority.history" || command == "issuance_protected_authority.context" || command == "issuance_term_authority.history" || command == "issuance_term_authority.context" || command == "issuance_draft_authority.history" || command == "issuance_draft_authority.context" {
		return true
	}
	if command == "result_evidence.advice" || command == "result_evidence.preparations" || command == "result_evidence.context" || command == "result_evidence.inspect" || command == "result_evidence.history" || command == "erp_result.inspect" {
		return true
	}
	if command == "document_evidence.inspect" || command == "erp_preparation.inspect" || command == "document_evidence.history" || command == "document_evidence.advice" || command == "document_evidence.context" {
		return true
	}
	if command == "erp_final.preview" || command == "erp_final.review" || command == "erp_final.prepare" || command == "financial_charge.review" || command == "financial_charge.prepare" || command == "financial_request_permission.inspect" || command == "document_authority.inspect" || command == "result_authority.inspect" || command == "issuance_protected_authority.inspect" || command == "issuance_term_authority.inspect" || command == "issuance_draft_authority.inspect" {
		return true
	}
	if command == "erp_final_permission.inspect" || command == "erp_final_request_permission.inspect" || command == "erp_final_authority.inspect" || command == "erp_final_policy.inspect" || command == "erp_final_policy.current" || command == "financial_permission.inspect" || command == "financial_authority.inspect" || command == "financial_policy.current" || command == "financial_policy.inspect" || command == "pricing_policy.prepare" || command == "pricing_policy.inspect" || command == "pricing_authority.inspect" || command == "input_authority.inspect" || command == "input.inspect" || command == "preservation.reproduce" {
		return true
	}
	rule, known := holdTable[command]
	switch {
	case !known:
		return false
	case rule.rule == holdAllow:
		return true
	case rule.rule == holdPeriodDecrease, rule.rule == holdRoleDecrease:
		return s.holdPeriodDecrease(caller, call, command)
	case rule.rule == holdRevokeApproval:
		n, ok := accesschange.Number(call.Target, accesschange.RequestPrefix)
		v, found := s.changes.Request(n, call.Answer.Workspace())
		return ok && found && v.Change.Kind == accesschange.ChangeRevoke
	}
	return false
}
