import type { DayRange, Policy, PolicyFields, ReportFilters, RunningSla, SlaReport } from '../domain/sla';

/** What the SLA screens need from the backend (spec 0034 §7). Every method may throw the module's errors. */
export interface SlaApiPort {
  listPolicies(archived: boolean): Promise<Policy[]>;
  createPolicy(fields: PolicyFields): Promise<Policy>;
  updatePolicy(id: string, version: number, fields: PolicyFields): Promise<Policy>;
  setArchived(id: string, archived: boolean): Promise<Policy>;
  /** Applies or changes the policy of a conversation. */
  apply(conversationId: string, policyId: string): Promise<RunningSla>;
  remove(conversationId: string): Promise<void>;
  report(range: DayRange, filters: ReportFilters): Promise<SlaReport>;
}
