import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import {
  type Assistant,
  type AssistantTestTurn,
  type ExternalFields,
  type ModelFields,
  type PromptKey,
  type ProviderFields,
  type Reading,
  type ReadingKind,
  type RewriteStyle,
  requestId,
  type Settings,
  type SuggestedReply,
} from '../../domain/ai';
import { AI_KEY } from './queries';

function useInvalidate() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: AI_KEY });
}

export function useSaveProvider() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({
    mutationFn: (v: { id: string | null; version: number; fields: ProviderFields }) =>
      v.id === null ? c.ai.createProvider(v.fields) : c.ai.updateProvider(v.id, v.version, v.fields),
    onSettled: done,
  });
}

export function useDeleteProvider() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({ mutationFn: (id: string) => c.ai.deleteProvider(id), onSettled: done });
}

export function useTestProvider() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({ mutationFn: (id: string) => c.ai.testProvider(id), onSettled: done });
}

export function useSaveModel() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({
    mutationFn: (v: { id: string | null; version: number; fields: ModelFields }) =>
      v.id === null
        ? c.ai.createModel(v.fields)
        : c.ai.updateModel(v.id, v.version, {
            model: v.fields.model,
            inputPrice: v.fields.inputPrice,
            outputPrice: v.fields.outputPrice,
            minutePrice: v.fields.minutePrice,
            vision: v.fields.vision,
          }),
    onSettled: done,
  });
}

export function useDeleteModel() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({ mutationFn: (id: string) => c.ai.deleteModel(id), onSettled: done });
}

export function useTestModel() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({ mutationFn: (id: string) => c.ai.testModel(id), onSettled: done });
}

export function useSaveSettings() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({ mutationFn: (s: Settings) => c.ai.saveSettings(s), onSettled: done });
}

export function useSavePrompt() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({
    mutationFn: (v: { key: PromptKey; content: string | null }) =>
      v.content === null ? c.ai.resetPrompt(v.key) : c.ai.savePrompt(v.key, v.content),
    onSettled: done,
  });
}

/** One AI action of a conversation; the summary of usage is read again after it. */
export type AiAction = { kind: 'rewrite'; text: string; style: RewriteStyle } | { kind: 'reply' } | { kind: 'summary' };

export function useAiAction(conversationId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ action, signal }: { action: AiAction; signal: AbortSignal }): Promise<string | SuggestedReply> => {
      const id = requestId();
      if (action.kind === 'rewrite') return c.ai.rewrite(conversationId, action.text, action.style, id, signal);
      if (action.kind === 'reply') return c.ai.suggestReply(conversationId, id, signal);
      return c.ai.summarize(conversationId, id, signal);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: [...AI_KEY, 'summary'] }),
  });
}

/** Asks the copilot; the chat and the usage are read again after it (spec 0041). */
export function useAskCopilot(conversationId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ message, signal }: { message: string; signal?: AbortSignal }) =>
      c.ai.askCopilot(conversationId, message, requestId(), signal),
    onSettled: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: [...AI_KEY, 'copilot', conversationId] }),
        qc.invalidateQueries({ queryKey: [...AI_KEY, 'summary'] }),
      ]),
  });
}

/** «Nuevo chat»: forgets the person's chat about the conversation. */
export function useClearCopilot(conversationId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => c.ai.clearCopilot(conversationId),
    onSettled: () => qc.invalidateQueries({ queryKey: [...AI_KEY, 'copilot', conversationId] }),
  });
}

/** A FAQ written from a resolved conversation (nothing is saved). */
export function useProposeFaq(conversationId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ signal }: { signal?: AbortSignal }) => c.ai.proposeFaq(conversationId, requestId(), signal),
    onSettled: () => qc.invalidateQueries({ queryKey: [...AI_KEY, 'summary'] }),
  });
}

export function useSaveAssistant() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({ mutationFn: (a: Assistant) => c.ai.saveAssistant(a), onSettled: done });
}

/** A turn of the assistant's test chat; it counts as usage, so the usage queries go stale. */
export function useTestAssistant() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { assistant: Assistant; turns: AssistantTestTurn[]; memories?: string[] }) =>
      c.ai.testAssistant(v.assistant, v.turns, requestId(), undefined, v.memories ?? []),
    // Only the usage changes: the form keeps what the admin typed.
    onSettled: () => qc.invalidateQueries({ queryKey: [...AI_KEY, 'usage'] }),
  });
}

/** «Transcribir» or «Reintentar» on an audio (spec 0054); the readings refetch after it. */
export function useRequestReading(conversationId: string) {
  const c = useContainer();
  const qc = useQueryClient();
  const key = [...AI_KEY, 'readings', conversationId];
  return useMutation({
    mutationFn: (v: { attachmentId: string; kind: ReadingKind }) => c.ai.requestReading(v.attachmentId, v.kind),
    onSuccess: (r) => {
      qc.setQueryData<Reading[]>(key, (old) => [...(old ?? []).filter((x) => x.attachmentId !== r.attachmentId), r]);
    },
    onSettled: () => qc.invalidateQueries({ queryKey: key }),
  });
}

// Spec 0064 §4.3: the external actions.

export function useSaveExternal() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({
    mutationFn: async (v: { id: string | null; version: number; fields: ExternalFields }) =>
      v.id === null
        ? c.ai.createExternal(v.fields)
        : { action: await c.ai.updateExternal(v.id, v.version, v.fields), secret: '' },
    onSettled: done,
  });
}

export function useDeleteExternal() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({ mutationFn: (id: string) => c.ai.deleteExternal(id), onSettled: done });
}

export function useRotateExternal() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({ mutationFn: (id: string) => c.ai.rotateExternalSecret(id), onSettled: done });
}

export function useTestExternal() {
  const c = useContainer();
  const done = useInvalidate();
  return useMutation({
    mutationFn: (v: { id: string; input: Record<string, unknown>; phone?: string; identifier?: string }) =>
      c.ai.testExternal(v.id, v.input, {
        ...(v.phone ? { phone: v.phone } : {}),
        ...(v.identifier ? { identifier: v.identifier } : {}),
      }),
    onSettled: done,
  });
}
