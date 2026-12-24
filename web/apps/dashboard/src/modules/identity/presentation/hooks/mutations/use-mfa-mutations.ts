import { useMutation, useQueryClient } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { MfaFactor } from '../../../domain/mfa';
import { CURRENT_USER_QUERY_KEY } from '../queries/use-current-user';
import { MFA_STATUS_QUERY_KEY } from '../queries/use-mfa-status';

/** Profile: start, confirm, turn off and new backup codes (spec 0036). Each refreshes the status. */
export function useMfaMutations() {
  const { mfa } = useContainer();
  const queryClient = useQueryClient();
  const refresh = () => queryClient.invalidateQueries({ queryKey: MFA_STATUS_QUERY_KEY });
  return {
    start: useMutation({ mutationFn: (password: string) => mfa.start(password) }),
    verify: useMutation({ mutationFn: (code: string) => mfa.verify(code), onSuccess: refresh }),
    disable: useMutation({
      mutationFn: ({ password, factor }: { password: string; factor: MfaFactor }) => mfa.disable(password, factor),
      onSuccess: refresh,
    }),
    regenerate: useMutation({ mutationFn: (code: string) => mfa.regenerateBackupCodes(code), onSuccess: refresh }),
  };
}

/**
 * Login: the second step and the setup a company requires. A session fills the user cache. With a
 * passkey (spec 0046) the browser answers a ceremony first; its answer is the factor.
 */
export function useMfaLogin() {
  const { mfa } = useContainer();
  const queryClient = useQueryClient();
  return {
    enrollStart: useMutation({ mutationFn: (challenge: string) => mfa.enrollStart(challenge) }),
    step: useMutation({
      mutationFn: async ({
        challenge,
        factor,
        remember,
      }: {
        challenge: string;
        factor: MfaFactor | 'passkey';
        remember?: boolean;
      }) => mfa.loginStep(challenge, factor === 'passkey' ? await mfa.passkeyFactor(challenge) : factor, remember),
      onSuccess: async ({ user }) => {
        await queryClient.cancelQueries({ queryKey: CURRENT_USER_QUERY_KEY });
        queryClient.setQueryData(CURRENT_USER_QUERY_KEY, user);
      },
    }),
  };
}
