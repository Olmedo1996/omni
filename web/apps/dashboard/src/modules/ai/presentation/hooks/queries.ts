import { keepPreviousData, useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { UsageGroupBy } from '../../domain/ai';

/** Every AI query starts with this key; realtime ai.usage.changed makes them stale. */
export const AI_KEY = ['ai'] as const;

export function useAiProviders() {
  const c = useContainer();
  return useQuery({ queryKey: [...AI_KEY, 'providers'], queryFn: () => c.ai.listProviders(), staleTime: 30_000 });
}

export function useAiModels() {
  const c = useContainer();
  return useQuery({ queryKey: [...AI_KEY, 'models'], queryFn: () => c.ai.listModels(), staleTime: 30_000 });
}

export function useAiSettings() {
  const c = useContainer();
  return useQuery({ queryKey: [...AI_KEY, 'settings'], queryFn: () => c.ai.getSettings(), staleTime: 30_000 });
}

export function useAiPrompts() {
  const c = useContainer();
  return useQuery({ queryKey: [...AI_KEY, 'prompts'], queryFn: () => c.ai.listPrompts(), staleTime: 60_000 });
}

/** The usage of a month (null: this month), grouped. */
export function useAiUsage(month: string | null, group: UsageGroupBy) {
  const c = useContainer();
  return useQuery({
    queryKey: [...AI_KEY, 'usage', month, group],
    queryFn: () => c.ai.usage(month, group),
    staleTime: 30_000,
    placeholderData: keepPreviousData,
  });
}

/** Whether the AI is available to the person and which actions have a model (every member). */
export function useAiSummary(enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...AI_KEY, 'summary'],
    queryFn: () => c.ai.summary(),
    staleTime: 60_000,
    retry: false,
    enabled,
  });
}

/** The person's chat with the copilot about a conversation (spec 0041). */
export function useCopilotHistory(conversationId: string, enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...AI_KEY, 'copilot', conversationId],
    queryFn: () => c.ai.copilotHistory(conversationId),
    staleTime: 60_000,
    enabled,
  });
}

/** The assistant that answers customers (spec 0048), for its settings tab. */
/** The contact attributes the assistant may read (spec 0064), for its Memoria settings. */
export function useContactAttributeChoices() {
  const c = useContainer();
  return useQuery({
    queryKey: [...AI_KEY, 'contact-attributes'],
    queryFn: () => c.ai.listContactAttributes(),
    staleTime: 60_000,
  });
}

/** The teams or conversation attributes the assistant's actions may use (spec 0064). */
export function useActionChoices(kind: 'teams' | 'conversation-attributes') {
  const c = useContainer();
  return useQuery({ queryKey: [...AI_KEY, 'choices', kind], queryFn: () => c.ai.listChoices(kind), staleTime: 60_000 });
}

export function useAiAssistant() {
  const c = useContainer();
  return useQuery({ queryKey: [...AI_KEY, 'assistant'], queryFn: () => c.ai.getAssistant(), staleTime: 30_000 });
}

/**
 * What the AI read from the files of a conversation (spec 0054): one query for every audio of
 * the thread. A message.updated of the conversation makes it stale; while a reading waits it
 * also asks again now and then, in case the event was missed.
 */
export function useReadings(conversationId: string, enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...AI_KEY, 'readings', conversationId],
    queryFn: () => c.ai.readings(conversationId),
    staleTime: 30_000,
    enabled,
    refetchInterval: (q) =>
      q.state.data?.some((r) => r.status === 'pending' || r.status === 'running') ? 5_000 : false,
  });
}

/** The external actions of the assistant (spec 0064 §4.3). */
export function useExternalActions() {
  const c = useContainer();
  return useQuery({ queryKey: [...AI_KEY, 'external'], queryFn: () => c.ai.listExternal(), staleTime: 30_000 });
}
