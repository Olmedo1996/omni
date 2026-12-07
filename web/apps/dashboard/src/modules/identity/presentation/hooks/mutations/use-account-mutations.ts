import { useMutation } from '@tanstack/react-query';

import { useContainer } from '@/shared/di/container-context';

import type { Signup } from '../../../application/use-cases/signup';

export function useSignup() {
  const { identity } = useContainer();
  return useMutation({ mutationFn: (input: Parameters<Signup>[0]) => identity.signup(input) });
}

export function useVerifyEmail() {
  const { identity } = useContainer();
  return useMutation({ mutationFn: (token: string) => identity.verifyEmail(token) });
}

export function useResendVerification() {
  const { identity } = useContainer();
  return useMutation({ mutationFn: (email: string) => identity.resendVerification(email) });
}

export function useForgotPassword() {
  const { identity } = useContainer();
  return useMutation({ mutationFn: (email: string) => identity.forgotPassword(email) });
}

export function useResetPassword() {
  const { identity } = useContainer();
  return useMutation({
    mutationFn: ({ token, password }: { token: string; password: string }) => identity.resetPassword(token, password),
  });
}
