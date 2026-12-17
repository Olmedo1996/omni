import { Button } from '@omni/ui/components/button';
import { Checkbox } from '@omni/ui/components/checkbox';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FieldGroup, FieldSet } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import type { Inbox, InboxChanges, InboxMember } from '../../domain/inbox';

export interface AssignmentPanelProps {
  inbox: Inbox;
  members: InboxMember[];
  /** Only admins of a live inbox change it; the rest see the values. */
  canEdit: boolean;
  pending: boolean;
  saved: boolean;
  error?: Message;
  fieldErrors: Record<string, string>;
  onSubmit: (changes: InboxChanges) => void;
  /** The member whose box is being saved, if any. */
  savingMember: string | null;
  memberError?: Message;
  onMemberChange: (userId: string, autoAssign: boolean) => void;
}

/**
 * «Asignación» of the inbox settings (spec 0027 §9): the switch, the limit per person and who
 * receives. The rules are written next to the switch, so nobody has to guess who gets what.
 */
export function AssignmentPanel(props: AssignmentPanelProps) {
  const { inbox, members, canEdit, pending, saved, error, fieldErrors, onSubmit } = props;
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [enabled, setEnabled] = useState(inbox.autoAssign);
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const raw = String(new FormData(e.currentTarget).get('auto_assign_max_per_agent') ?? '').trim();
    const max = raw === '' ? 0 : Number.parseInt(raw, 10);
    onSubmit({ autoAssign: enabled, autoAssignMaxPerAgent: Number.isFinite(max) ? max : -1 });
  };
  return (
    <div className="flex flex-col gap-8">
      {/* key: a reload shows the new values in the uncontrolled input. */}
      <form key={inbox.version} noValidate onSubmit={submit} aria-label={t('assignment.settings.title')}>
        <FieldGroup>
          <FieldSet disabled={!canEdit || pending}>
            <div className="flex flex-col gap-1">
              <CheckboxField
                id="inbox-auto-assign"
                label={t('assignment.settings.enabled')}
                checked={enabled}
                disabled={!canEdit || pending}
                onCheckedChange={setEnabled}
              />
              <p className="text-muted-foreground text-sm">{t('assignment.settings.enabledHint')}</p>
            </div>
            <TextField
              id="inbox-auto-assign-max"
              name="auto_assign_max_per_agent"
              type="number"
              min={1}
              max={100}
              inputMode="numeric"
              label={t('assignment.settings.max')}
              hint={t('assignment.settings.maxHint')}
              defaultValue={inbox.autoAssignMaxPerAgent ?? ''}
              error={translate(fieldErrors.auto_assign_max_per_agent)}
            />
          </FieldSet>
          {saved ? <FormStatus>{t('assignment.settings.saved')}</FormStatus> : null}
          <FormError message={translate(error)} />
          {canEdit ? (
            <Button type="submit" disabled={pending}>
              {pending ? t('assignment.settings.saving') : t('assignment.settings.save')}
            </Button>
          ) : (
            <p className="text-muted-foreground">{t('assignment.settings.readOnly')}</p>
          )}
        </FieldGroup>
      </form>
      <section aria-labelledby="inbox-auto-assign-members" className="flex flex-col gap-3">
        <h2 id="inbox-auto-assign-members" className="font-medium">
          {t('assignment.settings.members')}
        </h2>
        <p className="text-muted-foreground text-sm">{t('assignment.settings.membersHint')}</p>
        {members.length === 0 ? (
          <p className="text-muted-foreground">{t('assignment.settings.noMembers')}</p>
        ) : (
          <ul className="flex flex-col gap-2">
            {members.map((m) => (
              <li key={m.userId} className="flex flex-wrap items-center justify-between gap-2">
                <span>
                  <span className="font-medium">{m.displayName}</span>
                  <span className="block text-muted-foreground text-xs">{m.email}</span>
                </span>
                <span className="flex items-center gap-2 text-sm">
                  <Checkbox
                    id={`inbox-member-auto-${m.userId}`}
                    aria-label={t('assignment.settings.receivesNamed', { name: m.displayName })}
                    checked={m.autoAssign}
                    disabled={!canEdit || props.savingMember !== null}
                    onCheckedChange={(next) => props.onMemberChange(m.userId, next === true)}
                  />
                  <span aria-hidden="true">{t('assignment.settings.receives')}</span>
                </span>
              </li>
            ))}
          </ul>
        )}
        <FormError message={translate(props.memberError)} />
      </section>
    </div>
  );
}
