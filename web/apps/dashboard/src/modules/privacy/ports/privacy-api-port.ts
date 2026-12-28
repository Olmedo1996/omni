import type { BuiltinRule, CustomRule, HistoryReview, PrivacySettings, TestResult } from '../domain/privacy';

/** The rules that hide sensitive data (spec 0066 §7), for administrators. */
export interface PrivacyApiPort {
  get(): Promise<PrivacySettings>;
  save(settings: PrivacySettings): Promise<PrivacySettings>;
  test(text: string, rules: BuiltinRule[], custom: CustomRule[]): Promise<TestResult>;
  /** The last review of the history (spec 0066 §4.6); null when it never ran one. */
  latestReview(): Promise<HistoryReview | null>;
  startReview(): Promise<HistoryReview>;
}
