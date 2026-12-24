import { Button } from '@omni/ui/components/button';
import { TEXT_LINK } from '@omni/ui/lib/utils';
import { getRouteApi, Link, useRouter } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';
import { EmailNotVerifiedError, MfaRequiredError } from '../../domain/errors';
import { LoginForm } from '../components/login-form';
import { useLoginForm } from '../hooks/forms/use-login-form';
import { useResendVerification } from '../hooks/mutations/use-account-mutations';
import { useLogin } from '../hooks/mutations/use-login';
import { formErrorMessage, ssoLoginErrorMessage } from '../view-models/auth-error';
import { safeRedirect } from '../view-models/redirect';
import { LoginMfa } from './login-mfa';
import { PasskeyLogin } from './passkey-login';

// The two-step sign-in texts (spec 0036) load with this lazy page.
loadLazyTexts();

const route = getRouteApi('/public/login');

export function LoginPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const search = route.useSearch();
  const router = useRouter();
  const form = useLoginForm(search.email);
  const login = useLogin();
  const resend = useResendVerification();
  useDocumentTitle('identity.login.title');

  // An unconfirmed email can ask for a new link right here (spec 0003 §9).
  const resendAction =
    login.error instanceof EmailNotVerifiedError ? (
      resend.isSuccess ? (
        <p role="status">{t('identity.login.resent')}</p>
      ) : (
        <>
          <Button
            type="button"
            variant="outline"
            disabled={resend.isPending}
            onClick={() => resend.mutate(form.getValues('email'))}
          >
            {t('identity.login.resend')}
          </Button>
          {resend.error ? <p>{translate(formErrorMessage(resend.error))}</p> : null}
        </>
      )
    ) : undefined;

  // Right password, second step (spec 0036): the code of the app, or the setup a company requires.
  if (login.error instanceof MfaRequiredError) {
    return (
      <LoginMfa
        challenge={login.error.challenge}
        mode={login.error.mode}
        methods={login.error.methods}
        onDone={() => router.history.push(safeRedirect(search.redirect))}
        onBack={() => {
          form.setValue('password', '');
          login.reset();
        }}
      />
    );
  }

  return (
    <LoginForm
      form={form}
      pending={login.isPending}
      expired={search.expired === 1 && !login.error}
      error={login.error ? formErrorMessage(login.error) : ssoLoginErrorMessage(search.error)}
      errorAction={resendAction}
      onSubmit={(values) => {
        resend.reset();
        login.mutate(values, {
          // Only internal paths (safeRedirect): ?redirect= must not become an open redirect.
          onSuccess: () => router.history.push(safeRedirect(search.redirect)),
        });
      }}
      links={
        <>
          <PasskeyLogin onDone={() => router.history.push(safeRedirect(search.redirect))} />
          <Button asChild variant="outline" className="mt-4 w-full">
            <Link to="/login/sso" search={{ email: search.email }}>
              {t('identity.login.sso')}
            </Link>
          </Button>
          <p className="mt-6 flex flex-wrap justify-between gap-2">
            <Link to="/signup" className={TEXT_LINK}>
              {t('identity.login.createAccount')}
            </Link>
            <Link to="/forgot-password" className={TEXT_LINK}>
              {t('identity.login.forgot')}
            </Link>
          </p>
        </>
      }
    />
  );
}
