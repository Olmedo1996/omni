import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { MacroFields, ReplyFields } from '../../domain/reply';
import type { Signature } from '../../domain/signature';
import { MACROS_KEY, REPLIES_KEY, SIGNATURE_KEY } from './queries';

export function useSaveSignature() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (s: Signature) => c.replies.saveSignature(s),
    onSuccess: (saved) => qc.setQueryData(SIGNATURE_KEY, saved),
  });
}

export function useSaveReply() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string | null; version: number; fields: ReplyFields }) =>
      v.id === null ? c.replies.createReply(v.fields) : c.replies.updateReply(v.id, v.version, v.fields),
    onSettled: () => qc.invalidateQueries({ queryKey: REPLIES_KEY }),
  });
}

export function useDeleteReply() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => c.replies.deleteReply(id),
    onSettled: () => qc.invalidateQueries({ queryKey: REPLIES_KEY }),
  });
}

export function useSaveMacro() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { id: string | null; version: number; fields: MacroFields }) =>
      v.id === null ? c.replies.createMacro(v.fields) : c.replies.updateMacro(v.id, v.version, v.fields),
    onSettled: () => qc.invalidateQueries({ queryKey: MACROS_KEY }),
  });
}

export function useDeleteMacro() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => c.replies.deleteMacro(id),
    onSettled: () => qc.invalidateQueries({ queryKey: MACROS_KEY }),
  });
}

/**
 * Applies a macro with the key generated when its preview opened, so a double click or a retry
 * applies it once. The conversation, its timeline and the lists change, so they are read again
 * (the realtime events also arrive; this covers a slow socket).
 */
export function useApplyMacro(conversationId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { macroId: string; key: string; version: number }) =>
      c.replies.applyMacro(conversationId, v.macroId, v.key, v.version),
    onSettled: () => qc.invalidateQueries({ queryKey: ['conversations'] }),
  });
}
