import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type {
  Campaign,
  CampaignAction,
  Channel,
  ConsentMode,
  Draft,
  Keywords,
  RecipientState,
} from '../../domain/campaign';
import { isLive } from '../../domain/campaign';

export const CAMPAIGNS_KEY = ['campaigns'] as const;
// A running campaign's report moves; the page reads it again this often.
const LIVE_MS = 5_000;

export function useCampaigns() {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...CAMPAIGNS_KEY, 'list'],
    queryFn: ({ pageParam }) => c.campaigns.list(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
    refetchInterval: (q) =>
      q.state.data?.pages.some((p) => p.items.some((x) => isLive(x.status))) ? LIVE_MS * 2 : false,
  });
}

export function useCampaign(id: string, enabled = true) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CAMPAIGNS_KEY, 'detail', id],
    queryFn: () => c.campaigns.get(id),
    enabled,
    retry: false,
  });
}

export function useCampaignReport(id: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CAMPAIGNS_KEY, 'report', id],
    queryFn: () => c.campaigns.report(id),
    refetchInterval: (q) => (q.state.data && isLive(q.state.data.campaign.status) ? LIVE_MS : false),
  });
}

export function useRecipients(id: string, state: RecipientState) {
  const c = useContainer();
  return useInfiniteQuery({
    queryKey: [...CAMPAIGNS_KEY, 'recipients', id, state],
    queryFn: ({ pageParam }) => c.campaigns.recipients(id, state, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor ?? undefined,
  });
}

export function useTemplates(inboxId: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CAMPAIGNS_KEY, 'templates', inboxId],
    queryFn: () => c.campaigns.templates(inboxId),
    enabled: inboxId !== '',
    staleTime: 60_000,
    retry: false,
  });
}

export function usePreview(filter: string, mode: ConsentMode, channel: Channel, enabled: boolean) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CAMPAIGNS_KEY, 'preview', filter, mode, channel],
    queryFn: () => c.campaigns.preview(filter, mode, channel),
    enabled,
    placeholderData: keepPreviousData,
    retry: false,
  });
}

export function useKeywords() {
  const c = useContainer();
  return useQuery({ queryKey: [...CAMPAIGNS_KEY, 'keywords'], queryFn: () => c.campaigns.keywords() });
}

export function useSaveKeywords() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (k: Keywords) => c.campaigns.saveKeywords(k),
    onSuccess: (k) => qc.setQueryData([...CAMPAIGNS_KEY, 'keywords'], k),
  });
}

/** Writes a draft: a new one, or the one given at its version. */
export function useSaveDraft() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ draft, campaign }: { draft: Draft; campaign?: Campaign }) =>
      campaign ? c.campaigns.update(campaign.id, draft, campaign.version) : c.campaigns.create(draft),
    onSuccess: () => void qc.invalidateQueries({ queryKey: CAMPAIGNS_KEY }),
  });
}

export function useChangeCampaign() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ campaign, action, at }: { campaign: Campaign; action: CampaignAction; at?: Date | null }) =>
      c.campaigns.change(campaign.id, action, campaign.version, at),
    onSettled: () => void qc.invalidateQueries({ queryKey: CAMPAIGNS_KEY }),
  });
}

export function useDeleteCampaign() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (campaign: Campaign) => c.campaigns.remove(campaign.id, campaign.version),
    onSuccess: () => void qc.invalidateQueries({ queryKey: CAMPAIGNS_KEY }),
  });
}

export function useConsentEvents(contactId: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CAMPAIGNS_KEY, 'consent', contactId],
    queryFn: () => c.campaigns.consentEvents(contactId),
  });
}

export function useSetConsent(contactId: string, onDone?: () => void) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ status, note }: { status: 'granted' | 'revoked'; note: string }) =>
      c.campaigns.setConsent(contactId, status, note),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: [...CAMPAIGNS_KEY, 'consent', contactId] });
      onDone?.();
    },
  });
}

export function useUnsubscribeState(token: string) {
  const c = useContainer();
  return useQuery({
    queryKey: [...CAMPAIGNS_KEY, 'unsubscribe', token],
    queryFn: () => c.campaigns.unsubscribeState(token),
    retry: false,
  });
}

export function useUnsubscribe(token: string) {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => c.campaigns.unsubscribe(token),
    onSuccess: (s) => qc.setQueryData([...CAMPAIGNS_KEY, 'unsubscribe', token], s),
  });
}
