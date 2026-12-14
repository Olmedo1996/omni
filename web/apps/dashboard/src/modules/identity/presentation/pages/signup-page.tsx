import { TEXT_LINK } from '@omni/ui/lib/utils';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';
import { SsoRequiredError, ValidationError } from '../../domain/errors';
import { SignupForm, type SignupValues } from '../components/signup-form';
import { useSignupForm } from '../hooks/forms/use-account-forms';
import { useSignup } from '../hooks/mutations/use-account-mutations';
import { formErrorMessage, toFieldMessages } from '../view-models/auth-error';

const FIELDS = { email: 'email', display_name: 'displayName', password: 'password' } as const;

/** The browser's IANA time zone; the backend falls back to UTC when it is missing or unknown. */
function browserTimeZone(): string | undefined {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone;
  } catch {
    return undefined;
  }
}

export function SignupPage() {
  const { t } = useTranslation();
  const form = useSignupForm();
  const signup = useSignup();
  const [sentTo, setSentTo] = useState<string>();
  useDocumentTitle('identity.signup.title');

  const onSubmit = (values: SignupValues) =>
    signup.mutate(
      { ...values, timeZone: browserTimeZone() },
      {
        onSuccess: () => setSentTo(values.email.trim()),
        onError: (err) => {
          for (const [field, message] of Object.entries(toFieldMessages(err, FIELDS)))
            form.setError(field as keyof SignupValues, { message });
        },
      },
    );

  // Field errors go next to their field; the rest above the button.
  const err = signup.error;
  const error = err && !(err instanceof ValidationError) ? formErrorMessage(err) : undefined;

  return (
    <SignupForm
      form={form}
      onSubmit={onSubmit}
      pending={signup.isPending}
      error={error}
      sentTo={sentTo}
      links={
        <>
          {err instanceof SsoRequiredError ? (
            <p className="mt-4">
              <Link to="/login/sso" search={{ email: form.getValues('email').trim() }} className={TEXT_LINK}>
                {t('identity.login.sso')}
              </Link>
            </p>
          ) : null}
          <p className="mt-6">
            {t('identity.signup.haveAccount')}{' '}
            <Link to="/login" className={TEXT_LINK}>
              {t('identity.signup.login')}
            </Link>
          </p>
        </>
      }
    />
  );
}
