import { useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { ScopeFilter } from '../../domain/reply';

import { MACROS_KEY, REPLIES_KEY } from './macro-list';

export { MACROS_KEY, REPLIES_KEY, useMacros } from './macro-list';

/**
 * The replies the person can use: the shared ones and their own. The composer filters this list
 * as you type, so it is asked once and kept a while (at most 1000 + 200 short texts).
 */
export function useReplies(scope: ScopeFilter = 'all', enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...REPLIES_KEY, 'list', scope],
    queryFn: () => c.replies.listReplies({ scope }),
    staleTime: 60_000,
    enabled,
  });
}

export const SIGNATURE_KEY = ['signature'] as const;

/** The person's signature in the active company (spec 0080); kept a while, it rarely changes. */
export function useSignature(enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: SIGNATURE_KEY,
    queryFn: () => c.replies.getSignature(),
    staleTime: 5 * 60_000,
    enabled,
  });
}

export function useMacro(id: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...MACROS_KEY, 'detail', id],
    queryFn: () => c.replies.getMacro(id),
    enabled: id !== '',
    retry: false,
  });
}

/** What the macro would do on this conversation now. Never cached: it is read each time it opens. */
export function useMacroPreview(conversationId: string, macroId: string, enabled: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...MACROS_KEY, 'preview', conversationId, macroId],
    queryFn: () => c.replies.previewMacro(conversationId, macroId),
    enabled: enabled && conversationId !== '' && macroId !== '',
    gcTime: 0,
    staleTime: 0,
    retry: false,
  });
}
