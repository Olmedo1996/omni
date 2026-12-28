import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { BuiltinRule, CustomRule, PrivacySettings } from '../../domain/privacy';

export const PRIVACY_KEY = ['privacy', 'settings'] as const;

/** The rules of the company (spec 0066 §7). */
export function usePrivacySettings() {
  const c = useContainer();
  return useQuery({ queryKey: PRIVACY_KEY, queryFn: () => c.privacy.get() });
}

export function useSavePrivacySettings() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (s: PrivacySettings) => c.privacy.save(s),
    onSuccess: (saved) => qc.setQueryData(PRIVACY_KEY, saved),
  });
}

/** Tries rules on a text; nothing is stored. */
export function useTestPrivacyRules() {
  const c = useContainer();
  return useMutation({
    mutationFn: (v: { text: string; rules: BuiltinRule[]; custom: CustomRule[] }) =>
      c.privacy.test(v.text, v.rules, v.custom),
  });
}
