import { getRouteApi, useRouter } from '@tanstack/react-router';

import { LoginForm } from '../components/login-form';
import { useLoginForm } from '../hooks/forms/use-login-form';
import { useLogin } from '../hooks/mutations/use-login';
import { formErrorMessage } from '../view-models/auth-error';
import { safeRedirect } from '../view-models/redirect';

const route = getRouteApi('/login');

export function LoginPage() {
  const search = route.useSearch();
  const router = useRouter();
  const form = useLoginForm();
  const login = useLogin();

  return (
    <LoginForm
      form={form}
      pending={login.isPending}
      expired={search.expired === 1 && !login.error}
      error={login.error ? formErrorMessage(login.error) : undefined}
      onSubmit={(values) =>
        login.mutate(values, {
          // Only internal paths (safeRedirect): ?redirect= must not become an open redirect.
          onSuccess: () => router.history.push(safeRedirect(search.redirect)),
        })
      }
    />
  );
}
