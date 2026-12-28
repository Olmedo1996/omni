import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Textarea } from '@omni/ui/components/textarea';
import { EyeOffIcon, PencilIcon, Trash2Icon } from 'lucide-react';
import { type ReactNode, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import type { Message, MessageVersion } from '../../domain/conversation';

/** Editing and deleting messages in the thread (spec 0055): the page decides what each person may do. */
export interface ThreadChanges {
  canEdit: (m: Message) => boolean;
  canDelete: (m: Message) => boolean;
  /** Saves the new text; a rejection keeps the editor open with the text typed. */
  onEdit: (m: Message, body: string) => Promise<void>;
  onDelete: (m: Message) => void;
  /** Draws the earlier texts of a message; for a contact's deletion only when the person may read them. */
  versions?: (m: Message) => ReactNode;
  /** Whether the person may read what the contact took back (administrators). */
  seesRetracted?: boolean;
  /** Opens «Ocultar datos» for the message (spec 0066 §4.5), when the person may hide data by hand. */
  onStartRedact?: (m: Message) => void;
}

/** The text of a message, edited in place: Guardar keeps it, Cancelar or Escape leave it as it was. */
export function EditBox({
  m,
  onSave,
  onCancel,
}: {
  m: Message;
  onSave: (body: string) => Promise<void>;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [body, setBody] = useState(m.body);
  const [saving, setSaving] = useState(false);
  const input = useRef<HTMLTextAreaElement>(null);
  const empty = body.trim() === '';
  const save = () => {
    if (empty || saving) return;
    if (body === m.body) {
      onCancel();
      return;
    }
    setSaving(true);
    // A refused save leaves the text to fix: the focus goes back to it, since Guardar was disabled
    // while saving and the browser had moved the focus away (Escape would then reach nothing).
    onSave(body).then(onCancel, () => {
      setSaving(false);
      requestAnimationFrame(() => input.current?.focus());
    });
  };
  return (
    // Escape cancels from anywhere in the editor, also after a refused Guardar left the focus on it.
    // biome-ignore lint/a11y/noStaticElementInteractions: the keys belong to the textarea and buttons inside.
    <div
      className="flex min-w-64 flex-col gap-2"
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.preventDefault();
          e.stopPropagation();
          onCancel();
        }
      }}
    >
      <Textarea
        ref={input}
        aria-label={t('conversations.changes.editLabel')}
        value={body}
        autoFocus
        rows={Math.min(8, Math.max(2, body.split('\n').length))}
        className="bg-background text-foreground"
        onChange={(e) => setBody(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
            e.preventDefault();
            save();
          }
        }}
      />
      <div className="flex justify-end gap-2">
        <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
          {t('conversations.changes.cancel')}
        </Button>
        <Button type="button" size="sm" variant="secondary" disabled={empty || saving} onClick={save}>
          {t('conversations.changes.save')}
        </Button>
      </div>
    </div>
  );
}

/** Editar and Borrar among the actions of a message, when the person may. */
export function ChangeButtons({
  m,
  changes,
  onStartEdit,
}: {
  m: Message;
  changes: ThreadChanges;
  onStartEdit: () => void;
}) {
  const { t } = useTranslation();
  const note = m.kind === 'note';
  return (
    <>
      {changes.canEdit(m) ? (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-7"
          aria-label={t('conversations.changes.edit')}
          title={t('conversations.changes.edit')}
          onClick={onStartEdit}
        >
          <PencilIcon aria-hidden="true" />
        </Button>
      ) : null}
      {changes.canDelete(m) ? (
        <ConfirmDialog
          trigger={
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className="size-7"
              aria-label={t('conversations.changes.delete')}
              title={t('conversations.changes.delete')}
            >
              <Trash2Icon aria-hidden="true" />
            </Button>
          }
          title={note ? t('conversations.changes.deleteNoteTitle') : t('conversations.changes.deleteTitle')}
          description={
            note || m.deliveryStatus === 'failed'
              ? t('conversations.changes.deleteLocal')
              : t('conversations.changes.deleteChannel')
          }
          confirmLabel={t('conversations.changes.confirmDelete')}
          cancelLabel={t('conversations.changes.cancel')}
          onConfirm={() => changes.onDelete(m)}
        />
      ) : null}
      {changes.onStartRedact && (m.body !== '' || m.attachments.length > 0) ? (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-7"
          aria-label={t('conversations.changes.redact')}
          title={t('conversations.changes.redact')}
          onClick={() => changes.onStartRedact?.(m)}
        >
          <EyeOffIcon aria-hidden="true" />
        </Button>
      ) : null}
    </>
  );
}

/** «editado» beside the time; it opens the earlier texts when the page can draw them. */
export function EditedMark({ m, render }: { m: Message; render?: (m: Message) => ReactNode }) {
  const { t, i18n } = useTranslation();
  const [open, setOpen] = useState(false);
  if (!m.editedAt || m.deletedAt) return null;
  const when = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(m.editedAt);
  const title = t('conversations.changes.editedAt', { when });
  return (
    <span className="flex flex-col">
      {render ? (
        <button
          type="button"
          className="underline-offset-2 hover:underline"
          title={title}
          aria-expanded={open}
          onClick={() => setOpen((o) => !o)}
        >
          {t('conversations.changes.edited')}
        </button>
      ) : (
        <span title={title}>{t('conversations.changes.edited')}</span>
      )}
      {open && render ? render(m) : null}
    </span>
  );
}

/** For an administrator, what the contact said before taking the message back. */
export function RetractedToggle({ m, render }: { m: Message; render: (m: Message) => ReactNode }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  return (
    <div className="mt-1">
      <button type="button" className="text-xs underline opacity-80" onClick={() => setOpen((o) => !o)}>
        {open ? t('conversations.changes.hideRetracted') : t('conversations.changes.showRetracted')}
      </button>
      {open ? render(m) : null}
    </div>
  );
}

/** The earlier texts of a message, oldest first; what the contact took back is marked. */
export function VersionsList({
  versions,
  loading,
  failed,
}: {
  versions: readonly MessageVersion[] | undefined;
  loading: boolean;
  failed: boolean;
}) {
  const { t, i18n } = useTranslation();
  const fmt = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });
  if (loading) return <p className="text-xs opacity-80">{t('conversations.changes.versionsLoading')}</p>;
  if (failed) return <p className="text-xs opacity-80">{t('conversations.changes.versionsError')}</p>;
  if (!versions || versions.length === 0)
    return <p className="text-xs opacity-80">{t('conversations.changes.versionsEmpty')}</p>;
  return (
    <ol aria-label={t('conversations.changes.versions')} className="mt-1 flex flex-col gap-1 text-left">
      {versions.map((v) => (
        <li key={v.id} className="rounded-md border bg-background px-2 py-1 text-xs text-foreground">
          <span className="block text-muted-foreground">
            {v.retracted
              ? t('conversations.changes.retractedUntil', { when: fmt.format(v.createdAt) })
              : t('conversations.changes.versionUntil', { when: fmt.format(v.createdAt) })}
          </span>
          <span className="whitespace-pre-wrap break-words">{v.body}</span>
        </li>
      ))}
    </ol>
  );
}
