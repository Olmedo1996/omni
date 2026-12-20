import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { PolicyFields } from '../../domain/sla';
import { SLA_KEY } from './queries';

// The conversation's own queries are the conversations module's; their keys start with this.
const CONVERSATIONS_KEY = ['conversations'] as const;

export function useSavePolicy() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string | null; version: number; fields: PolicyFields }) =>
      v.id === null ? c.sla.createPolicy(v.fields) : c.sla.updatePolicy(v.id, v.version, v.fields),
    onSettled: () => qc.invalidateQueries({ queryKey: SLA_KEY }),
  });
}

export function useArchivePolicy() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string; archived: boolean }) => c.sla.setArchived(v.id, v.archived),
    onSettled: () => qc.invalidateQueries({ queryKey: SLA_KEY }),
  });
}

/** Applies, changes or (policyId null) removes the SLA of a conversation; the conversation is read again. */
export function useSetConversationSla(conversationId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (policyId: string | null) => {
      if (policyId === null) await c.sla.remove(conversationId);
      else await c.sla.apply(conversationId, policyId);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: CONVERSATIONS_KEY }),
  });
}
