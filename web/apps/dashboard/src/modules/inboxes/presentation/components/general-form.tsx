import { Button } from '@omni/ui/components/button';
import { FieldGroup, FieldSet } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { NativeSelectOption } from '@omni/ui/components/native-select';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import type { FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { type Message, useTranslateMessage } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';

import type { Inbox, InboxChanges, ReplyPolicy, SenderNameStyle } from '../../domain/inbox';

const POLICIES: readonly ReplyPolicy[] = ['open', 'assignee_only'];
const STYLES: readonly SenderNameStyle[] = ['friendly', 'professional'];

export interface GeneralFormProps {
  inbox: Inbox;
  /** Only admins of a live inbox edit; the rest see the values. */
  canEdit: boolean;
  pending: boolean;
  saved: boolean;
  error?: Message;
  /** Someone else saved in between: offer to reload. */
  conflict: boolean;
  fieldErrors: Record<string, string>;
  onSubmit: (changes: InboxChanges) => void;
  onReload: () => void;
}

/** Name and settings of the inbox, with the explanation of the reopen window. */
export function GeneralForm(props: GeneralFormProps) {
  const { inbox, canEdit, pending, saved, error, conflict, fieldErrors, onSubmit, onReload } = props;
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    onSubmit({
      name: String(f.get('name') ?? ''),
      replyPolicy: f.get('reply_policy') === 'assignee_only' ? 'assignee_only' : 'open',
      reopenWindowDays: Number.parseInt(String(f.get('reopen_window_days') ?? ''), 10) || 0,
      senderNameStyle: f.get('sender_name_style') === 'professional' ? 'professional' : 'friendly',
      businessName: String(f.get('business_name') ?? ''),
    });
  };
  return (
    // key: a reload shows the new values in the uncontrolled inputs.
    <form key={inbox.version} noValidate onSubmit={submit} aria-label={t('inboxes.detail.general')}>
      <FieldGroup>
        <FieldSet disabled={!canEdit || pending}>
          <TextField
            id="inbox-name"
            name="name"
            label={t('inboxes.general.name')}
            defaultValue={inbox.name}
            maxLength={LIMITS.nameMax}
            error={translate(fieldErrors.name)}
          />
          <SelectField
            id="inbox-reply-policy"
            name="reply_policy"
            label={t('inboxes.general.replyPolicy')}
            defaultValue={inbox.replyPolicy}
            error={translate(fieldErrors.reply_policy)}
          >
            {POLICIES.map((p) => (
              <NativeSelectOption key={p} value={p}>
                {t(`inboxes.general.replyPolicies.${p}`)}
              </NativeSelectOption>
            ))}
          </SelectField>
          <TextField
            id="inbox-reopen"
            name="reopen_window_days"
            type="number"
            min={0}
            max={365}
            inputMode="numeric"
            label={t('inboxes.general.reopenWindowDays')}
            hint={t('inboxes.general.reopenHelp')}
            defaultValue={inbox.reopenWindowDays}
            error={translate(fieldErrors.reopen_window_days)}
          />
          <SelectField
            id="inbox-sender-style"
            name="sender_name_style"
            label={t('inboxes.general.senderNameStyle')}
            defaultValue={inbox.senderNameStyle}
            error={translate(fieldErrors.sender_name_style)}
          >
            {STYLES.map((s) => (
              <NativeSelectOption key={s} value={s}>
                {t(`inboxes.general.senderNameStyles.${s}`)}
              </NativeSelectOption>
            ))}
          </SelectField>
          <TextField
            id="inbox-business-name"
            name="business_name"
            label={t('inboxes.general.businessName')}
            hint={t('inboxes.general.businessNameHint')}
            defaultValue={inbox.businessName ?? ''}
            maxLength={LIMITS.nameMax}
            error={translate(fieldErrors.business_name)}
          />
        </FieldSet>
        {saved ? <FormStatus>{t('inboxes.general.saved')}</FormStatus> : null}
        <FormError message={translate(error)}>
          {conflict ? (
            <Button type="button" variant="outline" onClick={onReload}>
              {t('inboxes.general.reload')}
            </Button>
          ) : null}
        </FormError>
        {canEdit ? (
          <Button type="submit" disabled={pending}>
            {pending ? t('inboxes.general.saving') : t('inboxes.general.save')}
          </Button>
        ) : (
          <p className="text-muted-foreground">{t('inboxes.general.readOnly')}</p>
        )}
      </FieldGroup>
    </form>
  );
}
