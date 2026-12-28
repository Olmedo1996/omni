import type { BuiltinRule, CustomRule, PrivacySettings, TestResult } from '../domain/privacy';

/** The rules that hide sensitive data (spec 0066 §7), for administrators. */
export interface PrivacyApiPort {
  get(): Promise<PrivacySettings>;
  save(settings: PrivacySettings): Promise<PrivacySettings>;
  test(text: string, rules: BuiltinRule[], custom: CustomRule[]): Promise<TestResult>;
}
