import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Label } from '@omni/ui/components/label';
import { SectionCard } from '@omni/ui/components/section-card';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Textarea } from '@omni/ui/components/textarea';
import { useId, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { MISSED_MESSAGE_MAX, PERMISSION_TEXT_MAX, type InboxCallSettings as Settings } from '../../domain/calls';
import { CallProblemError } from '../../domain/errors';
import { useInboxCallSettings, useSaveInboxCallSettings } from '../hooks/queries';

loadLazyTexts();

const ERRORS = ['version_conflict', 'provider_rejected', 'not_whatsapp'] as const;

function errorKey(err: unknown): `calls.settings.errors.${(typeof ERRORS)[number] | 'generic'}` {
  const code = err instanceof CallProblemError ? ERRORS.find((e) => e === err.code) : undefined;
  return `calls.settings.errors.${code ?? 'generic'}`;
}

/** The «Llamadas» tab of a WhatsApp inbox (spec 0069 §4). Admins only; read-only when archived. */
export function InboxCallSettings({ inboxId, readOnly = false }: { inboxId: string; readOnly?: boolean }) {
  const { t } = useTranslation();
  const current = useInboxCallSettings(inboxId);
  if (current.isPending) return <Skeleton className="h-40 w-full" />;
  if (current.isError) {
    return (
      <p role="alert" className="text-sm">
        {current.error instanceof CallProblemError ? t(errorKey(current.error)) : t('calls.settings.loadError')}
      </p>
    );
  }
  return <Form key={current.data.version} inboxId={inboxId} initial={current.data} readOnly={readOnly} />;
}

function Form({ inboxId, initial, readOnly }: { inboxId: string; initial: Settings; readOnly: boolean }) {
  const { t } = useTranslation();
  const save = useSaveInboxCallSettings(inboxId);
  const [draft, setDraft] = useState(initial);
  const [saved, setSaved] = useState(false);
  const ids = {
    enabled: useId(),
    message: useId(),
    hours: useId(),
    callback: useId(),
    permission: useId(),
    record: useId(),
    transcribe: useId(),
  };
  const tooLong = draft.missedMessage.length > MISSED_MESSAGE_MAX;
  const permissionTooLong = draft.permissionText.length > PERMISSION_TEXT_MAX;
  const invalid = tooLong || permissionTooLong;
  const set = (patch: Partial<Settings>) => {
    setSaved(false);
    setDraft((d) => ({ ...d, ...patch }));
  };
  return (
    <SectionCard title={t('calls.settings.title')} description={t('calls.settings.description')}>
      <form
        className="flex flex-col gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (invalid) return;
          save.mutate(
            { ...draft, missedMessage: draft.missedMessage.trim(), permissionText: draft.permissionText.trim() },
            { onSuccess: () => setSaved(true) },
          );
        }}
      >
        <div className="flex flex-col gap-1">
          <CheckboxField
            id={ids.enabled}
            label={t('calls.settings.enabled')}
            checked={draft.enabled}
            onCheckedChange={(enabled) => set({ enabled })}
            disabled={readOnly}
          />
          <p className="text-muted-foreground text-sm">{t('calls.settings.enabledHint')}</p>
        </div>
        <div className="flex flex-col gap-1">
          <Label htmlFor={ids.message}>{t('calls.settings.missedMessage')}</Label>
          <Textarea
            id={ids.message}
            value={draft.missedMessage}
            onChange={(e) => set({ missedMessage: e.target.value })}
            disabled={readOnly}
            aria-invalid={tooLong || undefined}
            aria-describedby={`${ids.message}-hint`}
          />
          <p id={`${ids.message}-hint`} className="text-muted-foreground text-sm">
            {tooLong ? t('calls.settings.tooLong') : t('calls.settings.missedMessageHint')}
          </p>
        </div>
        <div className="flex flex-col gap-1">
          <CheckboxField
            id={ids.hours}
            label={t('calls.settings.useInboxHours')}
            checked={draft.useInboxHours}
            onCheckedChange={(useInboxHours) => set({ useInboxHours })}
            disabled={readOnly}
          />
          <p className="text-muted-foreground text-sm">{t('calls.settings.useInboxHoursHint')}</p>
        </div>
        <div className="flex flex-col gap-1">
          <CheckboxField
            id={ids.callback}
            label={t('calls.settings.callbackPermission')}
            checked={draft.callbackPermission}
            onCheckedChange={(callbackPermission) => set({ callbackPermission })}
            disabled={readOnly}
          />
          <p className="text-muted-foreground text-sm">{t('calls.settings.callbackPermissionHint')}</p>
        </div>
        <div className="flex flex-col gap-1">
          <Label htmlFor={ids.permission}>{t('calls.settings.permissionText')}</Label>
          <Textarea
            id={ids.permission}
            value={draft.permissionText}
            onChange={(e) => set({ permissionText: e.target.value })}
            disabled={readOnly}
            aria-invalid={permissionTooLong || undefined}
            aria-describedby={`${ids.permission}-hint`}
          />
          <p id={`${ids.permission}-hint`} className="text-muted-foreground text-sm">
            {permissionTooLong ? t('calls.settings.permissionTooLong') : t('calls.settings.permissionTextHint')}
          </p>
        </div>
        <div className="flex flex-col gap-1">
          <CheckboxField
            id={ids.record}
            label={t('calls.settings.record')}
            checked={draft.record}
            onCheckedChange={(record) => set(record ? { record } : { record, transcribe: false })}
            disabled={readOnly}
          />
          <p className="text-muted-foreground text-sm">{t('calls.settings.recordHint')}</p>
        </div>
        <div className="flex flex-col gap-1">
          <CheckboxField
            id={ids.transcribe}
            label={t('calls.settings.transcribe')}
            checked={draft.transcribe}
            onCheckedChange={(transcribe) => set({ transcribe })}
            disabled={readOnly || !draft.record}
          />
          <p className="text-muted-foreground text-sm">{t('calls.settings.transcribeHint')}</p>
        </div>
        <FormError message={save.error ? t(errorKey(save.error)) : undefined} />
        {saved ? <FormStatus>{t('calls.settings.saved')}</FormStatus> : null}
        {readOnly ? null : (
          <div>
            <Button type="submit" disabled={save.isPending || invalid}>
              {t('calls.settings.save')}
            </Button>
          </div>
        )}
      </form>
    </SectionCard>
  );
}
