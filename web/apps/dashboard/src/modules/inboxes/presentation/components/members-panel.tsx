import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { NativeSelectOption } from '@omni/ui/components/native-select';
import { SelectField } from '@omni/ui/components/select-field';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Trash2Icon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import type { InboxMember } from '../../domain/inbox';

/** A person of the company who is not in the inbox yet. */
export interface Candidate {
  userId: string;
  displayName: string;
}

export interface MembersPanelProps {
  members: InboxMember[];
  /** People of the company that can still be added. */
  candidates: Candidate[];
  canManage: boolean;
  busy: boolean;
  error?: Message;
  onAdd: (userId: string) => void;
  onRemove: (userId: string) => void;
}

/** Members of the inbox; admins add one at a time from the company and remove (asking first). */
export function MembersPanel({ members, candidates, canManage, busy, error, onAdd, onRemove }: MembersPanelProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [pick, setPick] = useState('');
  const add = (e: FormEvent) => {
    e.preventDefault();
    if (!pick) return;
    onAdd(pick);
    setPick('');
  };
  return (
    <div className="flex flex-col gap-4">
      {members.length === 0 ? (
        <p className="text-muted-foreground">{t('inboxes.members.none')}</p>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('inboxes.members.title')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('inboxes.members.member')}</TableHead>
              <TableHead scope="col">{t('inboxes.members.role')}</TableHead>
              {canManage ? (
                <TableHead scope="col">
                  <span className="sr-only sm:not-sr-only">{t('inboxes.members.actions')}</span>
                </TableHead>
              ) : null}
            </TableRow>
          </TableHeader>
          <TableBody>
            {members.map((m) => (
              <TableRow key={m.userId}>
                <TableCell>
                  <span className="font-medium">{m.displayName}</span>
                  <span className="block text-muted-foreground text-xs">{m.email}</span>
                </TableCell>
                <TableCell>{t(`inboxes.roles.${m.role}`)}</TableCell>
                {canManage ? (
                  <TableCell>
                    <ConfirmDialog
                      trigger={
                        <Button type="button" variant="ghost" size="sm" disabled={busy}>
                          <Trash2Icon aria-hidden="true" />
                          <span className="sr-only">{t('inboxes.members.removeNamed', { name: m.displayName })}</span>
                          <span aria-hidden="true">{t('inboxes.members.remove')}</span>
                        </Button>
                      }
                      title={t('inboxes.members.removeConfirm', { name: m.displayName })}
                      description={t('inboxes.members.removeDescription')}
                      confirmLabel={t('inboxes.members.yesRemove')}
                      cancelLabel={t('inboxes.members.cancel')}
                      onConfirm={() => onRemove(m.userId)}
                    />
                  </TableCell>
                ) : null}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <FormError message={translate(error)} />
      {canManage ? (
        candidates.length === 0 ? (
          <p className="text-muted-foreground">{t('inboxes.members.nobodyToAdd')}</p>
        ) : (
          <form onSubmit={add} className="flex flex-wrap items-end gap-2" aria-label={t('inboxes.members.title')}>
            <SelectField
              id="inbox-add-member"
              label={t('inboxes.members.pick')}
              value={pick}
              onChange={(e) => setPick(e.target.value)}
            >
              <NativeSelectOption value="">{t('inboxes.members.pickPlaceholder')}</NativeSelectOption>
              {candidates.map((c) => (
                <NativeSelectOption key={c.userId} value={c.userId}>
                  {c.displayName}
                </NativeSelectOption>
              ))}
            </SelectField>
            <Button type="submit" disabled={busy || !pick}>
              {busy ? t('inboxes.members.adding') : t('inboxes.members.add')}
            </Button>
          </form>
        )
      ) : null}
    </div>
  );
}
