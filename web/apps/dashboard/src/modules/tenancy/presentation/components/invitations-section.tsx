import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { NativeSelectOption } from '@omni/ui/components/native-select';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import type { FormEvent } from 'react';
import { useTranslation } from 'react-i18next';

import { formatDateTime } from '@/shared/i18n/format';
import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import type { Invitation } from '../../domain/member';
import { ROLES, type Role } from '../../domain/role';

export interface InvitationsSectionProps {
  invitations: Invitation[];
  /** Of the person looking: dates are shown in it. */
  timeZone: string;
  invitePending: boolean;
  inviteError?: Message;
  inviteFieldErrors: Record<string, string>;
  /** Changes on each success, so the form clears. */
  inviteKey: number;
  busyId?: string;
  actionError?: Message;
  onInvite: (email: string, role: Role) => void;
  onResend: (id: string) => void;
  onRevoke: (id: string) => void;
}

/** Admins invite by email and manage the open invitations (spec 0004 §9). */
export function InvitationsSection(props: InvitationsSectionProps) {
  const { invitations, invitePending, inviteError, inviteFieldErrors, inviteKey, busyId, actionError } = props;
  const { t, i18n } = useTranslation();
  const translate = useTranslateMessage();
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    props.onInvite(String(f.get('email') ?? ''), (f.get('role') as Role) ?? 'agent');
  };
  const state = (i: Invitation) => {
    if (i.status === 'expired') return t('tenancy.invitations.expired');
    if (!i.lastSentAt) return t('tenancy.invitations.sending');
    return t('tenancy.invitations.expiresOn', { date: formatDateTime(i.expiresAt, i18n.language, props.timeZone) });
  };
  return (
    <SectionCard title={t('tenancy.invitations.title')}>
      <form key={inviteKey} noValidate onSubmit={submit} aria-label={t('tenancy.invitations.invite')}>
        <FieldGroup>
          <TextField
            id="invite-email"
            name="email"
            type="email"
            label={t('tenancy.fields.email')}
            required
            error={translate(inviteFieldErrors.email)}
          />
          <SelectField
            id="invite-role"
            name="role"
            label={t('tenancy.members.role')}
            defaultValue="agent"
            error={translate(inviteFieldErrors.role)}
          >
            {ROLES.map((r) => (
              <NativeSelectOption key={r} value={r}>
                {t(`tenancy.roles.${r}`)}
              </NativeSelectOption>
            ))}
          </SelectField>
          <FormError message={translate(inviteError)} />
          <Button type="submit" disabled={invitePending}>
            {invitePending ? t('tenancy.invitations.inviting') : t('tenancy.invitations.invite')}
          </Button>
        </FieldGroup>
      </form>
      <FormError message={translate(actionError)} />
      {invitations.length === 0 ? (
        <p className="text-muted-foreground">{t('tenancy.invitations.none')}</p>
      ) : (
        <ul aria-label={t('tenancy.invitations.open')} className="divide-y">
          {invitations.map((i) => (
            <li key={i.id} className="flex flex-wrap items-center gap-2 py-2">
              <span className="min-w-0 basis-full wrap-anywhere">
                {[
                  i.email,
                  t(`tenancy.roles.${i.role}`),
                  t('tenancy.invitations.invitedBy', {
                    name: i.invitedBy.displayName || t('tenancy.invitations.deletedAccount'),
                  }),
                  state(i),
                ].join(' · ')}
              </span>
              <Button
                type="button"
                variant="outline"
                disabled={busyId === i.id}
                aria-label={t('tenancy.invitations.resendTo', { email: i.email })}
                onClick={() => props.onResend(i.id)}
              >
                {t('tenancy.invitations.resend')}
              </Button>
              <Button
                type="button"
                variant="outline"
                disabled={busyId === i.id}
                aria-label={t('tenancy.invitations.revokeOf', { email: i.email })}
                onClick={() => props.onRevoke(i.id)}
              >
                {t('tenancy.invitations.revoke')}
              </Button>
            </li>
          ))}
        </ul>
      )}
    </SectionCard>
  );
}
