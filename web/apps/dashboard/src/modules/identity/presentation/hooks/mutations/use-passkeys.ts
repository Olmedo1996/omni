import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { passkeysSupported } from '@/shared/browser/passkeys';
import { useContainer } from '@/shared/di/container-context';

import { CURRENT_USER_QUERY_KEY } from '../queries/use-current-user';
import { MFA_STATUS_QUERY_KEY } from '../queries/use-mfa-status';
import { TRUSTED_DEVICES_QUERY_KEY } from '../queries/use-trusted-devices';

// Passkeys (spec 0046): each call asks the server for a ceremony, lets the browser answer it and
// sends the answer back.

export const PASSKEYS_QUERY_KEY = ['identity', 'passkeys'] as const;

export { passkeysSupported };

/** The passkeys of the signed-in person. */
export function usePasskeys() {
  const { mfa } = useContainer();
  return useQuery({ queryKey: PASSKEYS_QUERY_KEY, queryFn: () => mfa.passkeys() });
}

/** Add (password, then the browser), rename and remove; each refreshes the list and the status. */
export function usePasskeyMutations() {
  const { mfa } = useContainer();
  const queryClient = useQueryClient();
  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: PASSKEYS_QUERY_KEY });
    await queryClient.invalidateQueries({ queryKey: MFA_STATUS_QUERY_KEY });
    await queryClient.invalidateQueries({ queryKey: TRUSTED_DEVICES_QUERY_KEY });
  };
  return {
    add: useMutation({
      mutationFn: ({ password, name }: { password: string; name?: string }) => mfa.addPasskey(password, name),
      onSuccess: refresh,
    }),
    rename: useMutation({
      mutationFn: ({ id, name }: { id: string; name: string }) => mfa.renamePasskey(id, name),
      onSuccess: refresh,
    }),
    remove: useMutation({
      mutationFn: ({ id, password }: { id: string; password: string }) => mfa.removePasskey(id, password),
      onSuccess: refresh,
    }),
  };
}

/** Signing in with a passkey alone, from the login page. The session fills the user cache. */
export function usePasskeyLogin() {
  const { mfa } = useContainer();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => mfa.loginWithPasskey(),
    onSuccess: async (user) => {
      await queryClient.cancelQueries({ queryKey: CURRENT_USER_QUERY_KEY });
      queryClient.setQueryData(CURRENT_USER_QUERY_KEY, user);
    },
  });
}
