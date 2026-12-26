import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { FormError } from '@omni/ui/components/form-alert';
import { AlarmClockIcon, EllipsisIcon } from 'lucide-react';
import { type ReactNode, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCurrentUser } from '@/modules/identity';
import { useCompanyMembers } from '@/modules/tenancy';
import { formatDateTime } from '@/shared/i18n/format';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { type Reminder, sortForPanel } from '../../domain/reminder';
import { ReminderDialog } from '../components/reminder-dialog';
import { useConversationReminders, useCreateReminder, useDeleteReminder, useUpdateReminder } from '../hooks/queries';
import { errorKey } from '../view-models/messages';

loadLazyTexts();

/**
 * The reminders of a conversation in its side panel (spec 0052 §9): the person's and those they
 * set for someone else, with «Recordarme». `frame` wraps the body in the panel's folding section.
 */
export function ConversationReminders({
  conversationId,
  people,
  frame,
}: {
  conversationId: string;
  /** Who else sees the conversation: the reminder can be for them. */
  people: readonly { userId: string; displayName: string }[];
  frame: (title: string, body: ReactNode) => ReactNode;
}) {
  const { t, i18n } = useTranslation();
  const me = useCurrentUser().data?.id ?? '';
  const names = new Map((useCompanyMembers().data ?? []).map((m) => [m.userId, m.displayName]));
  const list = useConversationReminders(conversationId);
  const create = useCreateReminder(conversationId);
  const update = useUpdateReminder();
  const remove = useDeleteReminder();
  const [adding, setAdding] = useState(false);
  const [moving, setMoving] = useState<Reminder | null>(null);
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  const when = (d: Date) => formatDateTime(d, i18n.language, timeZone);
  const actionError = update.error ?? remove.error;

  const body = (
    <div className="flex flex-col gap-2">
      {sortForPanel(list.data ?? []).map((r) => (
        <div key={r.id} className="flex items-start gap-2 rounded-md border p-2" data-testid="reminder">
          <AlarmClockIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <div className="flex min-w-0 flex-1 flex-col gap-0.5">
            <div className="flex flex-wrap items-center gap-1">
              <span className="text-sm">{when(r.dueAt)}</span>
              {r.status === 'pending' ? null : (
                <Badge variant={r.status === 'due' ? 'secondary' : 'outline'}>
                  {t(`reminders.status.${r.status}`)}
                </Badge>
              )}
            </div>
            {r.note ? <p className="whitespace-pre-wrap break-words text-sm">{r.note}</p> : null}
            {r.userId !== me ? (
              <span className="text-muted-foreground text-xs">
                {t('reminders.panel.forPerson', { name: names.get(r.userId) ?? '' })}
              </span>
            ) : r.createdBy && r.createdBy !== me ? (
              <span className="text-muted-foreground text-xs">
                {t('reminders.panel.byPerson', { name: names.get(r.createdBy) ?? '' })}
              </span>
            ) : null}
            {r.onlyIfNoReply ? (
              <span className="text-muted-foreground text-xs">{t('reminders.panel.onlyIfNoReply')}</span>
            ) : null}
          </div>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button type="button" variant="ghost" size="icon-sm" aria-label={t('reminders.panel.actions')}>
                <EllipsisIcon aria-hidden="true" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {r.status === 'done' ? (
                <DropdownMenuItem onSelect={() => update.mutate({ id: r.id, change: { status: 'pending' } })}>
                  {t('reminders.panel.reopen')}
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem onSelect={() => update.mutate({ id: r.id, change: { status: 'done' } })}>
                  {t('reminders.panel.done')}
                </DropdownMenuItem>
              )}
              <DropdownMenuItem onSelect={() => setMoving(r)}>{t('reminders.panel.move')}</DropdownMenuItem>
              <DropdownMenuItem onSelect={() => remove.mutate(r.id)}>{t('reminders.panel.remove')}</DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      ))}
      {list.data && list.data.length === 0 ? (
        <p className="text-muted-foreground text-sm">{t('reminders.panel.empty')}</p>
      ) : null}
      {actionError ? <FormError message={t(errorKey(actionError))} /> : null}
      <div>
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={() => {
            create.reset();
            setAdding(true);
          }}
        >
          <AlarmClockIcon aria-hidden="true" />
          {t('reminders.panel.add')}
        </Button>
      </div>
      {adding ? (
        <ReminderDialog
          open
          onOpenChange={setAdding}
          people={people.filter((p) => p.userId !== me).map((p) => ({ value: p.userId, label: p.displayName }))}
          pending={create.isPending}
          error={create.error ? t(errorKey(create.error)) : undefined}
          onSubmit={(d) =>
            create.mutate({ ...d, clientId: crypto.randomUUID() }, { onSuccess: () => setAdding(false) })
          }
        />
      ) : null}
      {moving ? (
        <ReminderDialog
          open
          moving
          onOpenChange={(o) => (o ? undefined : setMoving(null))}
          initial={{ dueAt: moving.dueAt, note: moving.note }}
          people={[]}
          pending={update.isPending}
          error={update.error ? t(errorKey(update.error)) : undefined}
          onSubmit={(d) =>
            update.mutate(
              { id: moving.id, change: { dueAt: d.dueAt, note: d.note } },
              { onSuccess: () => setMoving(null) },
            )
          }
        />
      ) : null}
    </div>
  );
  return frame(t('reminders.panel.title'), body);
}
