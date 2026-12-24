import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

export const TRUSTED_DEVICES_QUERY_KEY = ['identity', 'devices'] as const;

/** The remembered devices of the signed-in person (spec 0046); only asked with two steps on. */
export function useTrustedDevices(enabled: boolean) {
  const { mfa } = useContainer();
  return useQuery({ queryKey: TRUSTED_DEVICES_QUERY_KEY, queryFn: () => mfa.devices(), enabled });
}

/** Forgetting one device or all of them; each refreshes the list. */
export function useForgetDevices() {
  const { mfa } = useContainer();
  const queryClient = useQueryClient();
  const refresh = () => queryClient.invalidateQueries({ queryKey: TRUSTED_DEVICES_QUERY_KEY });
  return {
    one: useMutation({ mutationFn: (id: string) => mfa.forgetDevice(id), onSuccess: refresh }),
    all: useMutation({ mutationFn: () => mfa.forgetDevices(), onSuccess: refresh }),
  };
}
