import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

export function useLogout() {
  const container = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => container.identity.logout(),
    // Nothing of the previous user may stay in memory for the next one on this browser.
    onSuccess: () => queryClient.clear(),
  });
}
