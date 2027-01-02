import { lazy, Suspense, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCan } from '@/modules/tenancy';

import type { Conversation } from '../../domain/conversation';
import { ScheduleError } from '../../domain/errors';
import type { ScheduledMessage } from '../../domain/scheduled';
import { ScheduledList } from '../components/scheduled-list';
import { usePeopleNames } from '../hooks/mentionables';
import { useCancelScheduled, useScheduled, useUpdateScheduled } from '../hooks/scheduled';
import { useDateText } from '../view-models/dates';

const ScheduleDialog = lazy(() => import('../components/schedule-dialog').then((m) => ({ default: m.ScheduleDialog })));

/** The scheduled messages of the open conversation and their changes (spec 0083). */
export function ScheduledPanel({ c, me }: { c: Conversation; me: string | null }) {
  const { t } = useTranslation();
  const items = useScheduled(c.id).data ?? [];
  const manager = useCan('conversations.reassign');
  const people = usePeopleNames();
  const dateText = useDateText();
  const update = useUpdateScheduled(c.id);
  const { mutate: cancel } = useCancelScheduled(c.id);
  const [editing, setEditing] = useState<ScheduledMessage | null>(null);
  const [error, setError] = useState<string | undefined>();

  return (
    <>
      <ScheduledList
        items={items}
        me={me}
        manager={manager}
        people={people}
        dateText={dateText}
        onEdit={(m) => {
          setError(undefined);
          setEditing(m);
        }}
        onCancel={(m) => cancel(m.id)}
      />
      {editing ? (
        <Suspense fallback={null}>
          <ScheduleDialog
            open
            editBody
            onOpenChange={(open) => {
              if (!open) setEditing(null);
            }}
            initial={editing}
            busy={update.isPending}
            error={error}
            onSubmit={(v) =>
              update.mutate(
                {
                  scheduledId: editing.id,
                  change: {
                    body: v.body.trim(),
                    ...(editing.format === 'markdown' ? { format: 'markdown' as const } : {}),
                    sendAt: v.sendAt,
                    cancelOnReply: v.cancelOnReply,
                    version: editing.version,
                  },
                },
                {
                  onSuccess: () => setEditing(null),
                  onError: (e) =>
                    setError(
                      t(
                        e instanceof ScheduleError
                          ? `conversations.scheduled.errors.${e.reason}`
                          : 'conversations.scheduled.errors.other',
                      ),
                    ),
                },
              )
            }
          />
        </Suspense>
      ) : null}
    </>
  );
}
