import { Skeleton } from '@omni/ui/components/skeleton';
import { type ReactNode, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';

import type { Memory } from '../../domain/contact';
import { VersionConflictError } from '../../domain/errors';
import { MemoriesPanel } from '../components/memories-panel';
import { useMemoryActions } from '../hooks/mutations';
import { useContactPermissions } from '../hooks/permissions';
import { useMemories } from '../hooks/queries';
import { useDateText } from '../view-models/dates';
import { errorMessage } from '../view-models/messages';

loadLazyTexts();

/** How long a deleted memory can still be brought back before it is deleted on the server. */
export const UNDO_MS = 6000;

/**
 * «Lo que recuerda la IA» (spec 0064 §9), on the contact page and in the conversation panel.
 * Deleting hides the memory at once and deletes it after a few seconds, unless the person undoes it.
 */
export function MemoriesSection({
  contactId,
  canChange = true,
  frame,
}: {
  contactId: string;
  /** False on a deleted contact. */
  canChange?: boolean;
  frame: (title: string, count: number | null, body: ReactNode) => ReactNode;
}) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const dateText = useDateText();
  const can = useContactPermissions();
  const memories = useMemories(contactId, can('read'));
  const actions = useMemoryActions(contactId);
  const [deleted, setDeleted] = useState<Memory | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pendingDelete = useRef<Memory | null>(null);
  const remove = actions.remove.mutate;

  const commit = () => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
    const m = pendingDelete.current;
    pendingDelete.current = null;
    setDeleted(null);
    if (m) remove(m.id);
  };
  const commitRef = useRef(commit);
  commitRef.current = commit;
  // Leaving the section deletes what was waiting for its undo.
  useEffect(() => () => commitRef.current(), []);

  if (!can('read')) return null;
  const all = memories.data ?? [];
  const shown = all.filter((m) => m.id !== deleted?.id);
  const failure = actions.add.error ?? actions.edit.error ?? actions.remove.error;
  const error = failure
    ? failure instanceof VersionConflictError
      ? t('memories.changed')
      : translate(errorMessage(failure))
    : undefined;

  const body = memories.isPending ? (
    <Skeleton className="h-10 w-full" />
  ) : memories.isError ? (
    <p className="text-muted-foreground text-sm">{t('memories.loadError')}</p>
  ) : (
    <MemoriesPanel
      memories={shown}
      canChange={canChange && can('write')}
      pending={actions.add.isPending || actions.edit.isPending}
      error={error}
      deleted={deleted}
      dateText={dateText}
      onAdd={(text) => actions.add.mutateAsync(text)}
      onEdit={(m, text) => actions.edit.mutateAsync({ memoryId: m.id, text, version: m.version })}
      onDelete={(m) => {
        commit();
        pendingDelete.current = m;
        setDeleted(m);
        timer.current = setTimeout(() => commitRef.current(), UNDO_MS);
      }}
      onUndo={() => {
        if (timer.current) clearTimeout(timer.current);
        timer.current = null;
        pendingDelete.current = null;
        setDeleted(null);
      }}
    />
  );
  return frame(t('memories.title'), memories.data ? shown.length : null, body);
}
