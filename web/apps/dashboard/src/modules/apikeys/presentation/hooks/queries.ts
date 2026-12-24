import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { NewKey } from '../../domain/apikeys';

export const APIKEYS_KEY = ['apikeys'] as const;

export function useApiKeys() {
  const c = useContainer();
  return useQuery({ queryKey: APIKEYS_KEY, queryFn: () => c.apiKeys.list() });
}

export function useCreateApiKey() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (k: NewKey) => c.apiKeys.create(k),
    onSuccess: () => void qc.invalidateQueries({ queryKey: APIKEYS_KEY }),
  });
}

export function useRevokeApiKey() {
  const c = useContainer();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => c.apiKeys.revoke(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: APIKEYS_KEY }),
  });
}
