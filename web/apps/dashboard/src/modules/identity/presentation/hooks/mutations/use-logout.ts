import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';

import { useContainer } from '@/shared/di/container-context';

export function useLogout() {
  const container = useContainer();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  return useMutation({
    mutationFn: () => container.identity.logout(),
    // Nothing of the previous user may stay in memory for the next one on this browser.
    // Here and not in the caller's mutate callbacks: clearing the cache unmounts the page that
    // asked, and TanStack Query drops the callbacks of an unmounted caller, which left the person
    // on a page with no session.
    onSuccess: async () => {
      queryClient.clear();
      await navigate({ to: '/login' });
    },
  });
}
