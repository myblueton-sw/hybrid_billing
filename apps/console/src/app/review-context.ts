import type { LiveScreens } from "./live-screens";

export function producerContext({ connectionInspection, liveIntake, liveReconcile, liveMeters, liveNormalized, liveRoles, receiptInspection, remaining }: LiveScreens): Record<string, string | null> {
  return connectionInspection
    ? {
        profile: "retained-focus-connections-v1",
        mode: "protected-local-read",
        period: null,
        organization: null,
        currency: null,
        scope: null,
        producer: "connection-reader",
        commands: "unconnected",
      }
    : liveIntake
      ? { profile: "intake-service-v1", mode: "service", period: null, organization: null, currency: null, scope: null, producer: "intake", commands: "connected" }
    : liveReconcile
      ? { profile: "reconciliation-service-v1", mode: "service", period: null, organization: null, currency: null, scope: null, producer: "reconciliation", commands: "connected" }
    : liveMeters
      ? { profile: "vm-history-service-v1", mode: "service", period: null, organization: null, currency: null, scope: null, producer: "vm-history", commands: "connected" }
    : liveNormalized || liveRoles
      ? { profile: "normalization-service-v1", mode: "service", period: null, organization: null, currency: null, scope: null, producer: liveRoles ? "source-roles" : "normalization", commands: "connected" }
    : receiptInspection
      ? {
          profile: "retained-focus-receipts-v1",
          mode: "protected-local-read",
          period: null,
          organization: null,
          currency: null,
          scope: null,
          producer: "receipt-reader",
          commands: "unconnected",
        }
      : remaining
        ? {
            profile: "commercial-frontend-unconnected",
            mode: "unconnected",
            period: null,
            organization: null,
            currency: null,
            scope: null,
            producer: "unbound",
            commands: "unconnected",
          }
        : {};
}
