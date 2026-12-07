import { MutationCache, QueryCache, QueryClient } from '@tanstack/react-query';

import { UnauthenticatedError } from '@/modules/identity';
import { ActiveTenantChangedError, NoActiveTenantError } from '@/modules/tenancy';

export interface QueryClientOptions {
  /** Called when a protected request finds the session gone (401 in the middle of use). */
  onUnauthenticated?: () => void;
  /** Called when the session lost its company in the middle of use (403 no_active_tenant). */
  onNoActiveTenant?: () => void;
  /** Called when another tab switched the session's company (409 active_tenant_changed). */
  onActiveTenantChanged?: () => void;
}

// Adapters turn HTTP errors into domain errors; a network failure rejects with a TypeError.
export function createQueryClient({
  onUnauthenticated,
  onNoActiveTenant,
  onActiveTenantChanged,
}: QueryClientOptions = {}): QueryClient {
  const onError = (err: unknown) => {
    if (err instanceof UnauthenticatedError) onUnauthenticated?.();
    if (err instanceof NoActiveTenantError) onNoActiveTenant?.();
    if (err instanceof ActiveTenantChangedError) onActiveTenantChanged?.();
  };
  return new QueryClient({
    queryCache: new QueryCache({ onError }),
    mutationCache: new MutationCache({ onError }),
    defaultOptions: {
      queries: {
        // Retrying cannot bring a session back.
        retry: (failures, err) =>
          !(
            err instanceof UnauthenticatedError ||
            err instanceof NoActiveTenantError ||
            err instanceof ActiveTenantChangedError
          ) && failures < 1,
        gcTime: 5 * 60 * 1000,
        refetchOnWindowFocus: false,
      },
    },
  });
}
