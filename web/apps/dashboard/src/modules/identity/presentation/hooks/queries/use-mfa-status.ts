import { useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

export const MFA_STATUS_QUERY_KEY = ['identity', 'mfa'] as const;

/** The two-step sign-in status of the signed-in person (spec 0036). */
export function useMfaStatus() {
  const container = useContainer();
  return useQuery({ queryKey: MFA_STATUS_QUERY_KEY, queryFn: () => container.mfa.status() });
}
