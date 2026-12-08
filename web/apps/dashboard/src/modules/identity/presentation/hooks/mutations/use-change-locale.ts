// Changing the language (spec 0006 §4 and §6, plan §4): it applies at once; with a session it
// is also saved in the account, and undone if that fails.
import { useMutation, useMutationState, useQueryClient } from '@tanstack/react-query';
import { useContainer } from '@/shared/di/container-context';
import { setLocale } from '@/shared/i18n';
import type { Locale } from '@/shared/preferences/locale';

import type { User } from '../../../domain/user';
import { CURRENT_USER_QUERY_KEY, useCurrentUser } from '../queries/use-current-user';

export const LOCALE_MUTATION_KEY = ['identity', 'locale'] as const;
/** Saves of the profile run one after another, in the order they were made. */
export const PROFILE_SCOPE = { id: 'identity-profile' };

export function useChangeLocale() {
  const { identity } = useContainer();
  const queryClient = useQueryClient();
  const { isPending } = useCurrentUser();
  // Callbacks live in useMutation, not in mutate(): the menu unmounts as soon as it closes.
  const save = useMutation({
    mutationKey: LOCALE_MUTATION_KEY,
    scope: PROFILE_SCOPE,
    // Offline it must fail and be undone, not wait paused.
    networkMode: 'always',
    mutationFn: (locale: Locale) => identity.updateProfile({ locale }),
    // A GET /me already on its way carries the old language.
    onMutate: () => queryClient.cancelQueries({ queryKey: CURRENT_USER_QUERY_KEY }),
    onSuccess: async (saved) => {
      await queryClient.cancelQueries({ queryKey: CURRENT_USER_QUERY_KEY });
      // A late answer must not bring back a person who already logged out.
      queryClient.setQueryData<User | null>(CURRENT_USER_QUERY_KEY, (old) => (old?.id === saved.id ? saved : old));
    },
    onError: async () => {
      // Only the last change undoes: an earlier failure is covered by the ones behind it.
      if (queryClient.isMutating({ mutationKey: LOCALE_MUTATION_KEY }) !== 1) return;
      const current = queryClient.getQueryData<User | null>(CURRENT_USER_QUERY_KEY);
      if (current) await setLocale(current.locale);
    },
  });
  const statuses = useMutationState({
    filters: { mutationKey: LOCALE_MUTATION_KEY },
    select: (mutation) => mutation.state.status,
  });

  return {
    /** False until we know whether there is a session. */
    ready: !isPending,
    failed: statuses.at(-1) === 'error',
    change: (locale: Locale) => {
      void setLocale(locale);
      // Asked now, not at the last render: emptying the cache (logout) does not re-render this.
      if (queryClient.getQueryData(CURRENT_USER_QUERY_KEY)) save.mutate(locale);
    },
  };
}
