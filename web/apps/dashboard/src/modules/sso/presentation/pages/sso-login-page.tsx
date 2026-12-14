import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { TextField } from '@omni/ui/components/text-field';
import { TEXT_LINK } from '@omni/ui/lib/utils';
import { getRouteApi, Link } from '@tanstack/react-router';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { ProviderButtons } from '../components/provider-buttons';
import { useDiscover } from '../hooks/mutations';
import { errorMessage } from '../view-models/messages';

const route = getRouteApi('/public/login/sso');

/** /login/sso (spec 0022 §6): the work email finds the company and its providers. */
export function SsoLoginPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const search = route.useSearch();
  const discover = useDiscover();
  const [email, setEmail] = useState(search.email ?? '');
  useDocumentTitle('sso.login.title');

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (email.trim() !== '') discover.mutate(email.trim());
  };
  const found = discover.data;

  return (
    <section>
      <PageHeader title={found?.tenantName ?? t('sso.login.title')} description={t('sso.login.description')} />
      {found && found.providers.length > 0 ? (
        <ProviderButtons options={found.providers} />
      ) : (
        <form noValidate onSubmit={submit}>
          <FieldGroup>
            {found ? <FormStatus>{t('sso.login.none')}</FormStatus> : null}
            <TextField
              id="sso-email"
              label={t('sso.login.email')}
              type="email"
              autoComplete="username"
              autoFocus
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
            <FormError message={discover.error ? translate(errorMessage(discover.error)) : undefined} />
            <Button type="submit" disabled={discover.isPending}>
              {discover.isPending ? t('sso.login.submitting') : t('sso.login.submit')}
            </Button>
          </FieldGroup>
        </form>
      )}
      <p className="mt-6">
        <Link to="/login" search={{ email: email.trim() || undefined }} className={TEXT_LINK}>
          {t('sso.login.back')}
        </Link>
      </p>
    </section>
  );
}
