import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { WebchatSettings } from '../../domain/webchat';
import { INBOXES_KEY } from './queries';

const settingsKey = (inboxId: string) => [...INBOXES_KEY, 'webchat', inboxId, 'settings'] as const;
const installKey = (inboxId: string) => [...INBOXES_KEY, 'webchat', inboxId, 'install'] as const;

/** The widget's settings (spec 0028 §7); every tab edits a part and saves all of them. */
export function useWebchatSettings(inboxId: string) {
  const c = useContainer();
  return useQuery({ queryKey: settingsKey(inboxId), queryFn: () => c.webchat.getSettings(inboxId), retry: false });
}

export function useSaveWebchatSettings(inboxId: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (s: WebchatSettings) => c.webchat.saveSettings(inboxId, s),
    onSuccess: (saved) => queryClient.setQueryData(settingsKey(inboxId), saved),
  });
}

/** Loads the settings again: after a version conflict, to see what someone else saved. */
export function useReloadWebchatSettings(inboxId: string) {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: settingsKey(inboxId) });
}

/** The snippet and the identity secret; admins only. */
export function useWebchatInstall(inboxId: string) {
  const c = useContainer();
  return useQuery({ queryKey: installKey(inboxId), queryFn: () => c.webchat.getInstall(inboxId), retry: false });
}

export function useRotateWebchatSecret(inboxId: string) {
  const c = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => c.webchat.rotateSecret(inboxId),
    onSuccess: (install) => queryClient.setQueryData(installKey(inboxId), install),
  });
}
