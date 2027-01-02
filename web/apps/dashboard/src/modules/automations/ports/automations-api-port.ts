import type { AutoReplies, Rule, RuleFields, RunsPage, TestResult } from '../domain/automation';

/**
 * What the automation screens need from the backend, one method per endpoint (spec 0031 §7).
 * Failures reject with the errors of domain/errors.ts; a 401 rejects with UnauthenticatedError.
 */
/** A stage of a pipeline as the rule editor names it (spec 0077). */
export interface StageChoice {
  id: string;
  pipeline: string;
  stage: string;
}

export interface AutomationsApiPort {
  listRules(): Promise<Rule[]>;
  createRule(fields: RuleFields): Promise<Rule>;
  updateRule(id: string, version: number, fields: RuleFields): Promise<Rule>;
  setActive(id: string, active: boolean): Promise<Rule>;
  cloneRule(id: string, prefix: string): Promise<Rule>;
  deleteRule(id: string): Promise<void>;
  reorder(ids: string[]): Promise<void>;
  testRule(fields: RuleFields): Promise<TestResult>;
  listRuns(id: string, cursor: string | null): Promise<RunsPage>;
  getAutoReplies(inboxId: string): Promise<AutoReplies>;
  saveAutoReplies(inboxId: string, value: AutoReplies): Promise<AutoReplies>;
  /** The stages of the pipelines, for the deal_stage condition (spec 0077). */
  stageChoices(): Promise<StageChoice[]>;
}
