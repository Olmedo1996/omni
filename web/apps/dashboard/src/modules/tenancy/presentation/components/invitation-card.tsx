import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { TextField } from '@omni/ui/components/text-field';
import type { FormEvent, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';

import type { InvitationPreview } from '../../domain/member';

/** Who invites to which company with which role. */
export function InvitationSummary({ preview }: { preview: InvitationPreview }) {
  const { t } = useTranslation();
  return (
    <p>
      {t('tenancy.invite.summary', {
        inviter: preview.inviterName || t('tenancy.invite.someone'),
        company: preview.tenantName,
        role: t(`tenancy.roles.${preview.role}`),
        email: preview.email,
      })}
    </p>
  );
}

export interface NewAccountFormProps {
  email: string;
  pending: boolean;
  error?: Message;
  /** Field name → message key. */
  fieldErrors: Record<string, string>;
  onSubmit: (displayName: string, password: string) => void;
}

/** Accept by creating the account of the invited email (spec 0004 §4). */
export function NewAccountForm({ email, pending, error, fieldErrors, onSubmit }: NewAccountFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    onSubmit(String(f.get('display_name') ?? ''), String(f.get('password') ?? ''));
  };
  return (
    <form noValidate onSubmit={submit} aria-label={t('tenancy.invite.createAndAccept')}>
      <FieldGroup>
        <p>{t('tenancy.invite.createFor', { email })}</p>
        <TextField
          id="invite-name"
          name="display_name"
          label={t('tenancy.fields.yourName')}
          autoComplete="name"
          required
          error={translate(fieldErrors.display_name)}
        />
        <TextField
          id="invite-password"
          name="password"
          type="password"
          label={t('tenancy.fields.password')}
          autoComplete="new-password"
          hint={t('tenancy.fields.passwordRange', LIMITS)}
          required
          error={translate(fieldErrors.password)}
        />
        <FormError message={translate(error)} />
        <Button type="submit" disabled={pending}>
          {pending ? t('tenancy.invite.accepting') : t('tenancy.invite.createAndAccept')}
        </Button>
      </FieldGroup>
    </form>
  );
}

export function InvitationLayout({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <section className="flex flex-col gap-5">
      <PageHeader title={t('tenancy.invite.title')} />
      {children}
    </section>
  );
}
