import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { SsoLinksSection } from '@/modules/sso';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { ValidationError } from '../../domain/errors';
import type { User } from '../../domain/user';
import { ChangePasswordForm } from '../components/change-password-form';
import { ProfileForm, type ProfileValues } from '../components/profile-form';
import { SessionsList } from '../components/sessions-list';
import { type TrustedDeviceRow, TrustedDevicesList } from '../components/trusted-devices-list';
import { useChangePasswordForm, useProfileForm } from '../hooks/forms/use-profile-forms';
import {
  useChangePassword,
  useRevokeOtherSessions,
  useRevokeSession,
  useUpdateProfile,
} from '../hooks/mutations/use-profile-mutations';
import { useCurrentUser } from '../hooks/queries/use-current-user';
import { useMfaStatus } from '../hooks/queries/use-mfa-status';
import { useSessions } from '../hooks/queries/use-sessions';
import { useForgetDevices, useTrustedDevices } from '../hooks/queries/use-trusted-devices';
import { formErrorMessage, toFieldMessages } from '../view-models/auth-error';
import { timeZoneOptions, toSessionRows } from '../view-models/profile';
import { MfaSection } from './mfa-section';
import { PasskeysSection } from './passkeys-section';

// The two-step sign-in texts (spec 0036) load with this lazy page.
loadLazyTexts();

/** Message for the form, unless every problem is already shown next to a field. */
const nonFieldError = (err: Error | null) =>
  err && !(err instanceof ValidationError) ? formErrorMessage(err) : undefined;

/** Only what the person touched: the rest may have changed elsewhere meanwhile. */
function changedFields(values: ProfileValues, dirty: Partial<Record<keyof ProfileValues, boolean>>) {
  return {
    ...(dirty.displayName ? { displayName: values.displayName } : {}),
    ...(dirty.locale ? { locale: values.locale } : {}),
    ...(dirty.timeZone ? { timeZone: values.timeZone } : {}),
  };
}

function ProfileSection({ user }: { user: User }) {
  const translate = useTranslateMessage();
  const form = useProfileForm(user);
  const update = useUpdateProfile();
  const timeZones = useMemo(() => timeZoneOptions(user.timeZone), [user.timeZone]);
  // The language also changes from the menu: the form follows it, so saving cannot undo it.
  const { resetField, setValue } = form;
  useEffect(() => {
    resetField('locale', { defaultValue: user.locale });
    // resetField does not notify the watchers of the field (the select), setValue does.
    setValue('locale', user.locale);
  }, [user.locale, resetField, setValue]);
  return (
    <ProfileForm
      form={form}
      email={user.email}
      timeZones={timeZones}
      pending={update.isPending}
      saved={update.isSuccess && !form.formState.isDirty}
      error={translate(nonFieldError(update.error))}
      onSubmit={(values) =>
        update.mutate(changedFields(values, form.formState.dirtyFields), {
          onSuccess: (saved) =>
            form.reset({ displayName: saved.displayName, locale: saved.locale, timeZone: saved.timeZone }),
          onError: (err) => {
            const fields = toFieldMessages(err, {
              display_name: 'displayName',
              locale: 'locale',
              time_zone: 'timeZone',
            } as const);
            for (const [field, message] of Object.entries(fields))
              form.setError(field as 'displayName' | 'locale' | 'timeZone', { message });
          },
        })
      }
    />
  );
}

function PasswordSection() {
  const translate = useTranslateMessage();
  const form = useChangePasswordForm();
  const change = useChangePassword();
  return (
    <ChangePasswordForm
      form={form}
      pending={change.isPending}
      done={change.isSuccess}
      error={translate(nonFieldError(change.error))}
      onSubmit={(values) =>
        change.mutate(values, {
          onSuccess: () => form.reset(),
          onError: (err) => {
            const fields = toFieldMessages(err, { current_password: 'current', new_password: 'next' } as const);
            for (const [field, message] of Object.entries(fields))
              form.setError(field as 'current' | 'next', { message });
          },
        })
      }
    />
  );
}

function SessionsSection({ timeZone }: { timeZone: string }) {
  const { i18n } = useTranslation();
  const translate = useTranslateMessage();
  const sessions = useSessions();
  const revoke = useRevokeSession();
  const revokeOthers = useRevokeOtherSessions();
  const navigate = useNavigate();
  const rows = useMemo(
    () => (sessions.data ? toSessionRows(sessions.data, i18n.language, timeZone) : undefined),
    [sessions.data, i18n.language, timeZone],
  );
  const actionError = revoke.error ?? revokeOthers.error;
  return (
    <SessionsList
      rows={rows}
      loadError={sessions.error ? translate(formErrorMessage(sessions.error)) : undefined}
      actionError={actionError ? translate(formErrorMessage(actionError)) : undefined}
      pending={revoke.isPending || revokeOthers.isPending}
      onRevoke={(row) =>
        revoke.mutate(
          { id: row.id, current: row.current },
          // Closing this browser's session is a logout (spec 0003 §9).
          { onSuccess: () => (row.current ? void navigate({ to: '/login' }) : undefined) },
        )
      }
      onRevokeOthers={() => revokeOthers.mutate()}
    />
  );
}

/** Remembered devices (spec 0046): shown once there is one. */
function TrustedDevicesSection({ timeZone }: { timeZone: string }) {
  const { t, i18n } = useTranslation();
  const translate = useTranslateMessage();
  const status = useMfaStatus().data;
  const devices = useTrustedDevices(status?.enabled === true || (status?.passkeys ?? 0) > 0);
  const forget = useForgetDevices();
  const [notice, setNotice] = useState('');
  const rows = useMemo<TrustedDeviceRow[]>(() => {
    const day = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeZone });
    return (devices.data ?? []).map((d) => ({
      id: d.id,
      label: d.label,
      remembered: day.format(d.createdAt),
      lastUsed: d.lastUsedAt ? day.format(d.lastUsedAt) : null,
      expires: day.format(d.expiresAt),
      current: d.current,
    }));
  }, [devices.data, i18n.language, timeZone]);
  if (rows.length === 0 && !notice) return null;
  const error = forget.one.error ?? forget.all.error;
  return (
    <TrustedDevicesList
      rows={rows}
      error={error ? translate(formErrorMessage(error)) : undefined}
      notice={notice || undefined}
      pending={forget.one.isPending || forget.all.isPending}
      onForget={(row) => forget.one.mutate(row.id, { onSuccess: () => setNotice(t('mfa.devices.forgotten')) })}
      onForgetAll={() => forget.all.mutate(undefined, { onSuccess: () => setNotice(t('mfa.devices.forgottenAll')) })}
    />
  );
}

export function ProfilePage() {
  // The guard already loaded the user; this reads the cache.
  const { data: user } = useCurrentUser();
  const { t } = useTranslation();
  useDocumentTitle('identity.profile.title');
  if (!user) return null;
  return (
    <PageContainer>
      <PageHeader title={t('identity.profile.pageTitle')} />
      <ProfileSection user={user} />
      <PasswordSection />
      <MfaSection />
      <PasskeysSection timeZone={user.timeZone} />
      <SsoLinksSection />
      <TrustedDevicesSection timeZone={user.timeZone} />
      <SessionsSection timeZone={user.timeZone} />
    </PageContainer>
  );
}
