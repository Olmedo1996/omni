import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { MAX_MEMORY_CHARS, type Memory } from '../../domain/contact';

export interface MemoriesPanelProps {
  memories: Memory[];
  /** May add, edit and delete (contacts.write, not on a deleted contact). */
  canChange: boolean;
  pending: boolean;
  /** A message to show, already translated. */
  error?: string;
  /** The memory deleted a moment ago, still undoable. */
  deleted: Memory | null;
  dateText: (d: Date) => string;
  onAdd: (text: string) => Promise<unknown>;
  onEdit: (m: Memory, text: string) => Promise<unknown>;
  onDelete: (m: Memory) => void;
  onUndo: () => void;
}

/** What the AI remembers of a contact (spec 0064 §9): each fact with where it came from, edited in place. */
export function MemoriesPanel(props: MemoriesPanelProps) {
  const { memories, canChange, pending } = props;
  const { t } = useTranslation();
  const [editing, setEditing] = useState<string | null>(null);
  const [draft, setDraft] = useState('');
  const [adding, setAdding] = useState(false);

  const add = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = e.currentTarget;
    const text = String(new FormData(form).get('text') ?? '').trim();
    if (!text) return;
    try {
      await props.onAdd(text);
      form.reset();
      setAdding(false);
    } catch {
      // The error shows from `error`; the text stays so nothing typed is lost.
    }
  };
  const save = async (m: Memory) => {
    const text = draft.trim();
    if (!text) return;
    try {
      await props.onEdit(m, text);
      setEditing(null);
    } catch {
      // Same: the editor stays open with the error.
    }
  };

  return (
    <section className="flex flex-col gap-2" aria-label={t('memories.title')}>
      <p className="text-muted-foreground text-xs">{t('memories.hint')}</p>
      {memories.length === 0 ? <p className="text-muted-foreground text-sm">{t('memories.empty')}</p> : null}
      <ul className="flex flex-col gap-2">
        {memories.map((m) => (
          <li key={m.id} className="rounded-md border px-2.5 py-2 text-sm">
            {editing === m.id ? (
              <form
                className="flex flex-col gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  void save(m);
                }}
              >
                <Input
                  aria-label={t('memories.editLabel')}
                  value={draft}
                  maxLength={MAX_MEMORY_CHARS}
                  autoFocus
                  onChange={(e) => setDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === 'Escape') setEditing(null);
                  }}
                />
                <div className="flex gap-2">
                  <Button type="submit" size="sm" disabled={pending}>
                    {t('memories.save')}
                  </Button>
                  <Button type="button" size="sm" variant="ghost" onClick={() => setEditing(null)}>
                    {t('memories.cancel')}
                  </Button>
                </div>
              </form>
            ) : (
              <>
                <p className="whitespace-pre-wrap break-words">{m.text}</p>
                <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-muted-foreground text-xs">
                  <Badge variant="secondary">{m.source === 'ai' ? t('memories.byAI') : t('memories.byPerson')}</Badge>
                  <span>
                    {m.source === 'person' && m.updatedBy
                      ? t('memories.whoWhen', { name: m.updatedBy.displayName, date: props.dateText(m.updatedAt) })
                      : props.dateText(m.updatedAt)}
                  </span>
                  {canChange ? (
                    <span className="ms-auto flex gap-1">
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        aria-label={t('memories.editOne', { text: m.text })}
                        onClick={() => {
                          setEditing(m.id);
                          setDraft(m.text);
                        }}
                      >
                        {t('memories.edit')}
                      </Button>
                      <Button
                        type="button"
                        size="sm"
                        variant="ghost"
                        aria-label={t('memories.deleteOne', { text: m.text })}
                        onClick={() => props.onDelete(m)}
                      >
                        {t('memories.delete')}
                      </Button>
                    </span>
                  ) : null}
                </div>
              </>
            )}
          </li>
        ))}
      </ul>
      {props.deleted ? (
        <div className="flex items-center gap-2 text-sm" role="status">
          <span className="text-muted-foreground">{t('memories.deleted')}</span>
          <Button type="button" size="sm" variant="outline" onClick={props.onUndo}>
            {t('memories.undo')}
          </Button>
        </div>
      ) : null}
      <FormError message={props.error} />
      {canChange ? (
        adding ? (
          <form onSubmit={add} className="flex flex-col gap-2">
            <Input
              name="text"
              aria-label={t('memories.newLabel')}
              placeholder={t('memories.newPlaceholder')}
              maxLength={MAX_MEMORY_CHARS}
              autoFocus
              disabled={pending}
            />
            <div className="flex gap-2">
              <Button type="submit" size="sm" disabled={pending}>
                {t('memories.save')}
              </Button>
              <Button type="button" size="sm" variant="ghost" onClick={() => setAdding(false)}>
                {t('memories.cancel')}
              </Button>
            </div>
          </form>
        ) : (
          <div>
            <Button type="button" size="sm" variant="outline" onClick={() => setAdding(true)}>
              {t('memories.add')}
            </Button>
          </div>
        )
      ) : null}
    </section>
  );
}
