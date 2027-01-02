import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';

import { useContainer } from '@/shared/di/container-context';

import type { UpdateProfile } from '../../../application/use-cases/update-profile';
import { CURRENT_USER_QUERY_KEY } from '../queries/use-current-user';
import { SESSIONS_QUERY_KEY } from '../queries/use-sessions';
import { TRUSTED_DEVICES_QUERY_KEY } from '../queries/use-trusted-devices';
import { PROFILE_SCOPE } from './use-change-locale';

export function useUpdateProfile() {
  const { identity } = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    // One at a time with the language changes of the menu, in the order they were made.
    scope: PROFILE_SCOPE,
    // Offline it must fail, not wait paused and hold the language changes behind it.
    networkMode: 'always',
    mutationFn: (changes: Parameters<UpdateProfile>[0]) => identity.updateProfile(changes),
    onSuccess: (user) => queryClient.setQueryData(CURRENT_USER_QUERY_KEY, user),
  });
}

export function useChangePassword() {
  const { identity } = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ current, next }: { current: string; next: string }) => identity.changePassword(current, next),
    // The backend closed every other session.
    onSuccess: () => queryClient.invalidateQueries({ queryKey: SESSIONS_QUERY_KEY }),
  });
}

/** Closes a session. For the current one this is a logout: the cache is cleared. */
export function useRevokeSession() {
  const { identity } = useContainer();
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  return useMutation({
    mutationFn: ({ id }: { id: string; current: boolean }) => identity.revokeSession(id),
    onSuccess: async (_void, { current }) => {
      if (!current) return queryClient.invalidateQueries({ queryKey: SESSIONS_QUERY_KEY });
      // Closing this browser's session is a logout (spec 0003 §9).
      // Here and not in the caller's mutate callbacks: clearing the cache unmounts the page that
      // asked, and TanStack Query drops the callbacks of an unmounted caller, which left the person
      // on a page with no session.
      queryClient.clear();
      await navigate({ to: '/login' });
    },
  });
}

export function useRevokeOtherSessions() {
  const { identity } = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => identity.revokeOtherSessions(),
    // Spec 0046: closing the other sessions also forgets the other remembered devices.
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: SESSIONS_QUERY_KEY }),
        queryClient.invalidateQueries({ queryKey: TRUSTED_DEVICES_QUERY_KEY }),
      ]),
  });
}
