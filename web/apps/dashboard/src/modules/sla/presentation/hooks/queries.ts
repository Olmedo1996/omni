import { keepPreviousData, useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { DayRange, ReportFilters } from '../../domain/sla';

export const SLA_KEY = ['sla'] as const;

/** The policies of the company; with `archived`, the archived ones too. */
export function usePolicies(archived = false, enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...SLA_KEY, 'policies', archived],
    queryFn: () => c.sla.listPolicies(archived),
    staleTime: 60_000,
    enabled,
  });
}

/** The SLA report of a range (spec 0034 §9). A read: kept a short while, never retried behind the person's back. */
export function useSlaReport(range: DayRange | null, filters: ReportFilters) {
  const c = useContainer();
  return useQuery({
    queryKey: [...SLA_KEY, 'report', range, filters],
    queryFn: () => c.sla.report(range as DayRange, filters),
    enabled: range !== null,
    staleTime: 30_000,
    retry: false,
    placeholderData: keepPreviousData,
  });
}
