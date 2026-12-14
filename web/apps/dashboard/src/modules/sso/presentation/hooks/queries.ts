import { useQuery } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

export const SSO_KEY = ['sso'] as const;

export function useAuthSettings(enabled = true) {
  const c = useContainer();
  return useQuery({ queryKey: [...SSO_KEY, 'settings'], queryFn: () => c.sso.getSettings(), enabled });
}

export function useAuthProviders(enabled = true) {
  const c = useContainer();
  return useQuery({ queryKey: [...SSO_KEY, 'providers'], queryFn: () => c.sso.listProviders(), enabled });
}

export function useAuthDomains(enabled = true) {
  const c = useContainer();
  return useQuery({ queryKey: [...SSO_KEY, 'domains'], queryFn: () => c.sso.listDomains(), enabled });
}

/** The company's sign-in page; nothing is retried, an unknown company has no providers. */
export function useTenantLogin(tenantId: string) {
  const c = useContainer();
  return useQuery({ queryKey: [...SSO_KEY, 'tenant-login', tenantId], queryFn: () => c.sso.tenantLogin(tenantId) });
}

/** The providers of the active company and whether this person is linked to each. */
export function useMySsoLinks(enabled: boolean) {
  const c = useContainer();
  return useQuery({ queryKey: [...SSO_KEY, 'my-links'], queryFn: () => c.sso.listMyLinks(), enabled, retry: false });
}
