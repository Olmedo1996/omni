import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { formatDateTime } from '@/shared/i18n/format';

import { PrivacyRetentionInvalidError, PrivacyVersionConflictError } from '../../domain/errors';
import { deletesMore, RETENTION_LIMITS, type Retention, type RetentionInput, validDays } from '../../domain/privacy';
import { usePreviewRetention, useRetention, useSaveRetention } from '../hooks/queries';

/**
 * Datos sensibles → Retención (spec 0085): how long the company keeps resolved conversations
 * and files. Off until turned on; what it deletes does not come back, so a change that deletes
 * more asks first, and the count of what would go is one button away.
 */
export function RetentionSection() {
  const { t } = useTranslation();
  const r = useRetention();
  return (
    <SectionCard title={t('privacy.retention.title')} description={t('privacy.retention.description')}>
      {r.isPending ? (
        <Skeleton className="h-24 w-full" aria-busy="true" />
      ) : r.isError ? (
        <FormError message={t('privacy.retention.loadError')} />
      ) : (
        <RetentionForm key={r.data.version} saved={r.data} />
      )}
    </SectionCard>
  );
}

function RetentionForm({ saved }: { saved: Retention }) {
  const { t, i18n } = useTranslation();
  const save = useSaveRetention();
  const preview = usePreviewRetention();
  const [convOn, setConvOn] = useState(saved.conversationDays !== null);
  const [convDays, setConvDays] = useState(String(saved.conversationDays ?? 365));
  const [filesOn, setFilesOn] = useState(saved.fileDays !== null);
  const [fileDays, setFileDays] = useState(String(saved.fileDays ?? 90));
  const [keepTag, setKeepTag] = useState(saved.keepTag);
  const [done, setDone] = useState(false);

  const next: RetentionInput = {
    conversationDays: convOn ? Number(convDays) : null,
    fileDays: filesOn ? Number(fileDays) : null,
    keepTag,
    version: saved.version,
  };
  const convOk = validDays(next.conversationDays, RETENTION_LIMITS.minConversationDays);
  const filesOk = validDays(next.fileDays, RETENTION_LIMITS.minFileDays);
  const ok = convOk && filesOk;
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  const submit = () => {
    setDone(false);
    save.mutate(next, { onSuccess: () => setDone(true) });
  };
  const counts = preview.data;

  return (
    <div className="flex flex-col gap-3">
      <CheckboxField
        id="retention-conv"
        label={t('privacy.retention.conversations')}
        checked={convOn}
        onCheckedChange={(v) => {
          setConvOn(v);
          preview.reset();
        }}
      />
      {convOn ? (
        <TextField
          id="retention-conv-days"
          type="number"
          min={RETENTION_LIMITS.minConversationDays}
          max={RETENTION_LIMITS.maxDays}
          label={t('privacy.retention.conversationDays')}
          value={convDays}
          onChange={(e) => {
            setConvDays(e.target.value);
            preview.reset();
          }}
          error={convOk ? undefined : t('privacy.retention.conversationRange')}
        />
      ) : null}
      <CheckboxField
        id="retention-files"
        label={t('privacy.retention.files')}
        checked={filesOn}
        onCheckedChange={(v) => {
          setFilesOn(v);
          preview.reset();
        }}
      />
      {filesOn ? (
        <TextField
          id="retention-file-days"
          type="number"
          min={RETENTION_LIMITS.minFileDays}
          max={RETENTION_LIMITS.maxDays}
          label={t('privacy.retention.fileDays')}
          value={fileDays}
          onChange={(e) => {
            setFileDays(e.target.value);
            preview.reset();
          }}
          error={filesOk ? undefined : t('privacy.retention.fileRange')}
        />
      ) : null}
      <TextField
        id="retention-keep-tag"
        label={t('privacy.retention.keepTag')}
        hint={t('privacy.retention.keepTagHint')}
        maxLength={32}
        value={keepTag}
        onChange={(e) => {
          setKeepTag(e.target.value);
          preview.reset();
        }}
      />
      {saved.lastRunAt ? (
        <p className="text-sm text-muted-foreground">
          {t('privacy.retention.lastRun', {
            date: formatDateTime(saved.lastRunAt, i18n.language, zone),
            conversations: saved.lastConversations,
            files: saved.lastFiles,
          })}
        </p>
      ) : null}
      {counts ? (
        <FormStatus>
          {t('privacy.retention.preview', { conversations: counts.conversations, files: counts.files })}
        </FormStatus>
      ) : null}
      {preview.error ? <FormError message={t('privacy.retention.previewError')} /> : null}
      {save.error ? (
        <FormError
          message={
            save.error instanceof PrivacyVersionConflictError
              ? t('privacy.conflict')
              : save.error instanceof PrivacyRetentionInvalidError
                ? t('privacy.retention.invalid')
                : t('privacy.error')
          }
        />
      ) : null}
      {done ? <FormStatus>{t('privacy.retention.saved')}</FormStatus> : null}
      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          disabled={!ok || preview.isPending || (!convOn && !filesOn)}
          onClick={() => preview.mutate(next)}
        >
          {t('privacy.retention.count')}
        </Button>
        {deletesMore(saved, next) ? (
          <ConfirmDialog
            trigger={
              <Button type="button" disabled={!ok || save.isPending}>
                {t('privacy.retention.save')}
              </Button>
            }
            title={t('privacy.retention.confirmTitle')}
            description={t('privacy.retention.confirm')}
            confirmLabel={t('privacy.retention.confirmButton')}
            cancelLabel={t('privacy.manual.cancel')}
            onConfirm={submit}
          />
        ) : (
          <Button type="button" disabled={!ok || save.isPending} onClick={submit}>
            {t('privacy.retention.save')}
          </Button>
        )}
      </div>
    </div>
  );
}
