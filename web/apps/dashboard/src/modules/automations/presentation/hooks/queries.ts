import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { AutoReplies, Rule, RuleFields } from '../../domain/automation';

export const AUTOMATIONS_KEY = ['automations'] as const;

export function useRules() {
  const c = useContainer();
  return useQuery({ queryKey: [...AUTOMATIONS_KEY, 'rules'], queryFn: () => c.automations.listRules() });
}

/** The history of a rule, newest first, a page at a time. */
export function useRuns(id: string) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...AUTOMATIONS_KEY, 'runs', id],
    queryFn: ({ pageParam }) => c.automations.listRuns(id, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next,
    enabled: id !== '',
    retry: false,
  });
}

export function useAutoReplies(inboxId: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...AUTOMATIONS_KEY, 'auto-replies', inboxId],
    queryFn: () => c.automations.getAutoReplies(inboxId),
    retry: false,
  });
}

const rulesKey = [...AUTOMATIONS_KEY, 'rules'];

export function useSaveRule() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { rule: Rule | null; fields: RuleFields }) =>
      v.rule === null
        ? c.automations.createRule(v.fields)
        : c.automations.updateRule(v.rule.id, v.rule.version, v.fields),
    onSettled: () => qc.invalidateQueries({ queryKey: rulesKey }),
  });
}

export function useSetActive() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; active: boolean }) => c.automations.setActive(v.id, v.active),
    onSettled: () => qc.invalidateQueries({ queryKey: rulesKey }),
  });
}

export function useCloneRule() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; prefix: string }) => c.automations.cloneRule(v.id, v.prefix),
    onSettled: () => qc.invalidateQueries({ queryKey: rulesKey }),
  });
}

export function useDeleteRule() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => c.automations.deleteRule(id),
    onSettled: () => qc.invalidateQueries({ queryKey: rulesKey }),
  });
}

/** Moves the rules to the new order; the list shows it at once and is read again after. */
export function useReorder() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (rules: Rule[]) => c.automations.reorder(rules.map((r) => r.id)),
    onMutate: (rules) => qc.setQueryData<Rule[]>(rulesKey, rules),
    onSettled: () => qc.invalidateQueries({ queryKey: rulesKey }),
  });
}

export function useTestRule() {
  const c = useContainer();
  return useMutation({ mutationFn: (fields: RuleFields) => c.automations.testRule(fields) });
}

export function useSaveAutoReplies(inboxId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: AutoReplies) => c.automations.saveAutoReplies(inboxId, v),
    onSuccess: (saved) => qc.setQueryData([...AUTOMATIONS_KEY, 'auto-replies', inboxId], saved),
  });
}

/** The stages of the pipelines as «Pipeline · Stage» (spec 0077), for the deal_stage condition. */
export function useStageChoices() {
  const c = useContainer();
  return useQuery({
    queryKey: [...AUTOMATIONS_KEY, 'stages'],
    queryFn: async () =>
      (await c.automations.stageChoices()).map((s) => ({ value: s.id, label: `${s.pipeline} · ${s.stage}` })),
    staleTime: 30_000,
  });
}
