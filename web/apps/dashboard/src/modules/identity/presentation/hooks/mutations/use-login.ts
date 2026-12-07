import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import { CURRENT_USER_QUERY_KEY } from '../queries/use-current-user';

export function useLogin() {
  const container = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ email, password }: { email: string; password: string }) => container.identity.login(email, password),
    // The guard reads the current user from the cache: fill it so it does not ask again.
    onSuccess: (user) => queryClient.setQueryData(CURRENT_USER_QUERY_KEY, user),
  });
}
