import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FieldDescription, FieldGroup, FieldLegend, FieldSet } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { type Message, useTranslateMessage } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';

import {
  FILE_KINDS,
  type FileKind,
  type Inbox,
  type InboxChanges,
  type ReplyPolicy,
  type SenderNameStyle,
} from '../../domain/inbox';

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
  /** Days a person may answer with Meta's human agent tag (spec 0051); 0 when the channel has none. */
  humanAgentDays?: number;
  /** The channel can bring the public comments of the posts (spec 0061). */
  comments?: boolean;
}

/** Name and settings of the inbox, with the explanation of the reopen window. */
export function GeneralForm(props: GeneralFormProps) {
  // key: a reload starts again from the saved values.
  return <GeneralFormBody key={props.inbox.version} {...props} />;
}

function GeneralFormBody(props: GeneralFormProps) {
  const {
    inbox,
    canEdit,
    pending,
    saved,
    error,
    conflict,
    fieldErrors,
    onSubmit,
    onReload,
    humanAgentDays = 0,
    comments = false,
  } = props;
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [kinds, setKinds] = useState<FileKind[]>(inbox.incomingFileKinds);
  const [humanAgent, setHumanAgent] = useState(inbox.humanAgentTag);
  const [takesComments, setTakesComments] = useState(inbox.commentsEnabled);
  const toggle = (kind: FileKind, on: boolean) =>
    setKinds((now) => FILE_KINDS.filter((k) => (k === kind ? on : now.includes(k))));
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    onSubmit({
      name: String(f.get('name') ?? ''),
      replyPolicy: f.get('reply_policy') === 'assignee_only' ? 'assignee_only' : 'open',
      reopenWindowDays: Number.parseInt(String(f.get('reopen_window_days') ?? ''), 10) || 0,
      senderNameStyle: f.get('sender_name_style') === 'professional' ? 'professional' : 'friendly',
      businessName: String(f.get('business_name') ?? ''),
      incomingFileKinds: kinds,
      ...(humanAgentDays > 0 ? { humanAgentTag: humanAgent } : {}),
      ...(comments ? { commentsEnabled: takesComments } : {}),
    });
  };
  return (
    <form noValidate onSubmit={submit} aria-label={t('inboxes.detail.general')}>
      <FieldGroup>
        <FieldSet grid disabled={!canEdit || pending}>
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
            options={POLICIES.map((p) => ({ value: p, label: t(`inboxes.general.replyPolicies.${p}`) }))}
          />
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
            options={STYLES.map((s) => ({ value: s, label: t(`inboxes.general.senderNameStyles.${s}`) }))}
          />
          <TextField
            id="inbox-business-name"
            name="business_name"
            label={t('inboxes.general.businessName')}
            hint={t('inboxes.general.businessNameHint')}
            defaultValue={inbox.businessName ?? ''}
            maxLength={LIMITS.nameMax}
            error={translate(fieldErrors.business_name)}
          />
          <FieldSet>
            <FieldLegend variant="label">{t('attachments.inboxKinds.legend')}</FieldLegend>
            <FieldDescription>{t('attachments.inboxKinds.hint')}</FieldDescription>
            {FILE_KINDS.map((kind) => (
              <CheckboxField
                key={kind}
                id={`inbox-file-kind-${kind}`}
                label={t(`attachments.inboxKinds.kinds.${kind}`)}
                checked={kinds.includes(kind)}
                onCheckedChange={(on) => toggle(kind, on)}
                disabled={!canEdit || pending}
              />
            ))}
            {fieldErrors.incoming_file_kinds ? (
              <p className="text-destructive text-sm">{translate(fieldErrors.incoming_file_kinds)}</p>
            ) : null}
          </FieldSet>
          {humanAgentDays > 0 ? (
            <div className="flex flex-col gap-1">
              <CheckboxField
                id="inbox-human-agent"
                label={t('inboxes.general.humanAgent', { count: humanAgentDays })}
                checked={humanAgent}
                onCheckedChange={setHumanAgent}
                disabled={!canEdit || pending}
              />
              <p className="text-muted-foreground text-sm">{t('inboxes.general.humanAgentHint')}</p>
            </div>
          ) : null}
          {comments ? (
            <div className="flex flex-col gap-1">
              <CheckboxField
                id="inbox-comments"
                label={t('inboxes.general.comments')}
                checked={takesComments}
                onCheckedChange={setTakesComments}
                disabled={!canEdit || pending}
              />
              <p className="text-muted-foreground text-sm">{t('inboxes.general.commentsHint')}</p>
            </div>
          ) : null}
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
