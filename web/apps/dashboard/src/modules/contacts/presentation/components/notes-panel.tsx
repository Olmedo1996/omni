import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { Label } from '@omni/ui/components/label';
import { Textarea } from '@omni/ui/components/textarea';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import type { Note } from '../../domain/contact';
import { useDateText } from '../view-models/dates';

export interface NotesPanelProps {
  notes: Note[];
  /** The person who looks: only they edit their notes. */
  myUserId: string | undefined;
  /** May add notes (not on a deleted contact). */
  canAdd: boolean;
  /** May edit their own notes. */
  canEdit: boolean;
  /** Anyone's note can be deleted (contacts.delete). */
  canDeleteAny: boolean;
  hasMore: boolean;
  loadingMore: boolean;
  pending: boolean;
  error?: Message;
  onAdd: (body: string) => Promise<unknown>;
  onEdit: (noteId: string, body: string) => Promise<unknown>;
  onDelete: (noteId: string) => void;
  onLoadMore: () => void;
}

/** The internal notes of a contact: newest first, plain text. */
export function NotesPanel(props: NotesPanelProps) {
  const { notes, myUserId, canAdd, canEdit, canDeleteAny, pending, error } = props;
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const dateText = useDateText();
  const [editing, setEditing] = useState<string | null>(null);
  const [draft, setDraft] = useState('');

  const add = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = e.currentTarget;
    const body = String(new FormData(form).get('body') ?? '').trim();
    if (!body) return;
    try {
      await props.onAdd(body);
      form.reset();
    } catch {
      // The error is shown from `error`; the text stays so nothing typed is lost.
    }
  };
  const save = async (noteId: string) => {
    try {
      await props.onEdit(noteId, draft);
      setEditing(null);
    } catch {
      // Same: keep the editor open with the error.
    }
  };

  return (
    <div className="flex flex-col gap-4">
      {canAdd ? (
        <form onSubmit={add} className="flex flex-col gap-2" aria-label={t('contacts.notesPanel.label')}>
          <Label htmlFor="new-note">{t('contacts.notesPanel.label')}</Label>
          <Textarea id="new-note" name="body" maxLength={5000} disabled={pending} />
          <div>
            <Button type="submit" disabled={pending}>
              {pending ? t('contacts.notesPanel.adding') : t('contacts.notesPanel.add')}
            </Button>
          </div>
        </form>
      ) : (
        <p className="text-muted-foreground text-sm">{t('contacts.notesPanel.readOnlyDeleted')}</p>
      )}
      <FormError message={translate(error)} />
      {notes.length === 0 ? (
        <p className="text-muted-foreground">{t('contacts.notesPanel.empty')}</p>
      ) : (
        <ul className="flex flex-col gap-3">
          {notes.map((n) => {
            const mine = n.author.userId === myUserId;
            return (
              <li key={n.id} className="rounded-lg border p-3">
                {editing === n.id ? (
                  <div className="flex flex-col gap-2">
                    <Label htmlFor={`edit-${n.id}`}>{t('contacts.notesPanel.editLabel')}</Label>
                    <Textarea
                      id={`edit-${n.id}`}
                      value={draft}
                      maxLength={5000}
                      onChange={(e) => setDraft(e.target.value)}
                    />
                    <div className="flex gap-2">
                      <Button type="button" disabled={pending} onClick={() => void save(n.id)}>
                        {t('contacts.notesPanel.save')}
                      </Button>
                      <Button type="button" variant="outline" onClick={() => setEditing(null)}>
                        {t('contacts.notesPanel.cancel')}
                      </Button>
                    </div>
                  </div>
                ) : (
                  <>
                    <p className="whitespace-pre-wrap break-words">{n.body}</p>
                    <p className="mt-2 text-muted-foreground text-xs">
                      {t('contacts.notesPanel.by', { name: n.author.displayName, date: dateText(n.createdAt) })}
                      {n.editedAt ? ` · ${t('contacts.notesPanel.edited')}` : ''}
                    </p>
                    <div className="mt-2 flex gap-2">
                      {canEdit && mine ? (
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          onClick={() => {
                            setEditing(n.id);
                            setDraft(n.body);
                          }}
                        >
                          {t('contacts.notesPanel.edit')}
                        </Button>
                      ) : null}
                      {mine || canDeleteAny ? (
                        <ConfirmDialog
                          trigger={
                            <Button type="button" variant="outline" size="sm">
                              {t('contacts.notesPanel.delete')}
                            </Button>
                          }
                          title={t('contacts.notesPanel.deleteTitle')}
                          description={t('contacts.notesPanel.deleteDescription')}
                          confirmLabel={t('contacts.notesPanel.delete')}
                          cancelLabel={t('contacts.notesPanel.cancel')}
                          onConfirm={() => props.onDelete(n.id)}
                        />
                      ) : null}
                    </div>
                  </>
                )}
              </li>
            );
          })}
        </ul>
      )}
      {props.hasMore ? (
        <div>
          <Button type="button" variant="outline" disabled={props.loadingMore} onClick={props.onLoadMore}>
            {t('contacts.notesPanel.loadMore')}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
