import { useNavigate } from '@tanstack/react-router';
import { useMemo } from 'react';

import { ValidationError } from '../../domain/errors';
import type { User } from '../../domain/user';
import { ChangePasswordForm } from '../components/change-password-form';
import { ProfileForm } from '../components/profile-form';
import { SessionsList } from '../components/sessions-list';
import { PASSWORD_HINT } from '../hooks/forms/schemas';
import { useChangePasswordForm, useProfileForm } from '../hooks/forms/use-profile-forms';
import {
  useChangePassword,
  useRevokeOtherSessions,
  useRevokeSession,
  useUpdateProfile,
} from '../hooks/mutations/use-profile-mutations';
import { useCurrentUser } from '../hooks/queries/use-current-user';
import { useSessions } from '../hooks/queries/use-sessions';
import { formErrorMessage, toFieldMessages } from '../view-models/auth-error';
import { timeZoneOptions, toSessionRows } from '../view-models/profile';

/** Message for the form, unless every problem is already shown next to a field. */
const nonFieldError = (err: Error | null) =>
  err && !(err instanceof ValidationError) ? formErrorMessage(err) : undefined;

function ProfileSection({ user }: { user: User }) {
  const form = useProfileForm(user);
  const update = useUpdateProfile();
  const timeZones = useMemo(() => timeZoneOptions(user.timeZone), [user.timeZone]);
  return (
    <ProfileForm
      form={form}
      email={user.email}
      timeZones={timeZones}
      pending={update.isPending}
      saved={update.isSuccess && !form.formState.isDirty}
      error={nonFieldError(update.error)}
      onSubmit={(values) =>
        update.mutate(values, {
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
  const form = useChangePasswordForm();
  const change = useChangePassword();
  return (
    <ChangePasswordForm
      form={form}
      passwordHint={PASSWORD_HINT}
      pending={change.isPending}
      done={change.isSuccess}
      error={nonFieldError(change.error)}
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
  const sessions = useSessions();
  const revoke = useRevokeSession();
  const revokeOthers = useRevokeOtherSessions();
  const navigate = useNavigate();
  const rows = useMemo(
    () => (sessions.data ? toSessionRows(sessions.data, timeZone) : undefined),
    [sessions.data, timeZone],
  );
  const actionError = revoke.error ?? revokeOthers.error;
  return (
    <SessionsList
      rows={rows}
      loadError={sessions.error ? formErrorMessage(sessions.error) : undefined}
      actionError={actionError ? formErrorMessage(actionError) : undefined}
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

export function ProfilePage() {
  // The guard already loaded the user; this reads the cache.
  const { data: user } = useCurrentUser();
  if (!user) return null;
  return (
    <>
      <h1>Tu cuenta</h1>
      <ProfileSection user={user} />
      <PasswordSection />
      <SessionsSection timeZone={user.timeZone} />
    </>
  );
}
