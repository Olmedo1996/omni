import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { BuiltinRule, CustomRule, PrivacySettings, RetentionInput } from '../../domain/privacy';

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

export const REVIEW_KEY = ['privacy', 'history-review'] as const;

/** The last review of the history (spec 0066 §4.6), read again every 2 s while it runs. */
export function useHistoryReview() {
  const c = useContainer();
  return useQuery({
    queryKey: REVIEW_KEY,
    queryFn: () => c.privacy.latestReview(),
    refetchInterval: (q) => (q.state.data?.status === 'running' ? 2000 : false),
  });
}

export function useStartHistoryReview() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => c.privacy.startReview(),
    onSuccess: (r) => qc.setQueryData(REVIEW_KEY, r),
    onError: () => void qc.invalidateQueries({ queryKey: REVIEW_KEY }),
  });
}

export const RETENTION_KEY = ['privacy', 'retention'] as const;

/** The company's retention (spec 0085). */
export function useRetention() {
  const c = useContainer();
  return useQuery({ queryKey: RETENTION_KEY, queryFn: () => c.privacy.retention() });
}

export function useSaveRetention() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (r: RetentionInput) => c.privacy.saveRetention(r),
    onSuccess: (saved) => qc.setQueryData(RETENTION_KEY, saved),
  });
}

/** What a retention would delete now; nothing changes. */
export function usePreviewRetention() {
  const c = useContainer();
  return useMutation({ mutationFn: (r: RetentionInput) => c.privacy.previewRetention(r) });
}
