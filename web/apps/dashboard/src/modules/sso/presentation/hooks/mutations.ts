import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { ProviderFields, ProviderStatus, SettingsFields } from '../../domain/sso';
import { SSO_KEY } from './queries';

/** Every change can move the counters the settings show, so the whole module is refreshed. */
function useSsoMutation<A, R>(fn: (a: A) => Promise<R>) {
  const qc = useQueryClient();
  return useMutation({ mutationFn: fn, onSettled: () => qc.invalidateQueries({ queryKey: SSO_KEY }) });
}

export function useDiscover() {
  const c = useContainer();
  return useMutation({ mutationFn: (email: string) => c.sso.discover(email) });
}

export function useUpdateSettings() {
  const c = useContainer();
  return useSsoMutation(({ fields, version }: { fields: SettingsFields; version: number }) =>
    c.sso.updateSettings(fields, version),
  );
}

export function useCreateProvider() {
  const c = useContainer();
  return useSsoMutation((fields: ProviderFields) => c.sso.createProvider(fields));
}

export function useUpdateProvider() {
  const c = useContainer();
  return useSsoMutation(({ id, fields, version }: { id: string; fields: Partial<ProviderFields>; version: number }) =>
    c.sso.updateProvider(id, fields, version),
  );
}

export function useSetProviderStatus() {
  const c = useContainer();
  return useSsoMutation(({ id, status, version }: { id: string; status: ProviderStatus; version: number }) =>
    c.sso.setProviderStatus(id, status, version),
  );
}

export function useDeleteProvider() {
  const c = useContainer();
  return useSsoMutation(({ id, version }: { id: string; version: number }) => c.sso.deleteProvider(id, version));
}

export function useCheckProvider() {
  const c = useContainer();
  return useMutation({ mutationFn: (id: string) => c.sso.checkProvider(id) });
}

/** Starts a test sign-in and sends the browser to the provider. */
export function useStartProviderTest() {
  const c = useContainer();
  return useMutation({
    mutationFn: (id: string) => c.sso.startProviderTest(id),
    onSuccess: (url) => window.location.assign(url),
  });
}

export function useAddDomain() {
  const c = useContainer();
  return useSsoMutation((domain: string) => c.sso.addDomain(domain));
}

export function useVerifyDomain() {
  const c = useContainer();
  return useSsoMutation((id: string) => c.sso.verifyDomain(id));
}

export function useDeleteDomain() {
  const c = useContainer();
  return useSsoMutation((id: string) => c.sso.deleteDomain(id));
}

/** Starts linking the person's account and sends the browser to the provider. */
export function useStartLink() {
  const c = useContainer();
  return useMutation({
    mutationFn: (providerId: string) => c.sso.startLink(providerId),
    onSuccess: (url) => window.location.assign(url),
  });
}
