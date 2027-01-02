import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { FormError } from '@omni/ui/components/form-alert';
import {
  ActivityIcon,
  ArrowLeftIcon,
  BotIcon,
  CheckIcon,
  ChevronDownIcon,
  RotateCcwIcon,
  UserCheckIcon,
  UserRoundIcon,
  WorkflowIcon,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { ConversationFaqButton, ConversationSummaryButton } from '@/modules/ai';
import { ConversationCallButton } from '@/modules/calls';
import { useCurrentUser } from '@/modules/identity';
import { useInbox } from '@/modules/inboxes';
import { ConversationSlaMenu } from '@/modules/sla';
import { useTeamMembers, useTeams } from '@/modules/teams';
import { useCan, useCompanyMembers } from '@/modules/tenancy';

import { type Conversation, type ConversationTone, slaUrgency } from '../../domain/conversation';
import { SlaChip } from '../components/sla-chip';
import { SnoozeMenu } from '../components/snooze-menu';
import {
  useAssign,
  useClaim,
  useSendMessage,
  useSetResolved,
  useSnooze,
  useStopAssistant,
  useStopFlow,
} from '../hooks/mutations';
import { cx } from '../view-models/classes';
import { useDateText } from '../view-models/dates';
import { errorMessage } from '../view-models/messages';
import { useMinuteClock } from '../view-models/sla';
import { ContactName } from './conversation-list';

/** Who owns it and what the agent can do with it; every failure shows its message right here. */
export function ConversationHeader({
  c,
  onBack,
  onContact,
  onResolved,
  showActivity,
  onShowActivity,
}: {
  c: Conversation;
  onBack: () => void;
  /** Opens the contact panel on a screen too narrow to show it beside the thread (spec 0070). */
  onContact?: () => void;
  /** Whether the thread shows its activity, and how to change it (spec 0039). */
  showActivity?: boolean;
  onShowActivity?: (on: boolean) => void;
  /** Resolved from here: the inbox may open the next conversation (spec 0026 §4). */
  onResolved?: () => void;
}) {
  const { t } = useTranslation();
  const me = useCurrentUser().data?.id ?? null;
  const members = useCompanyMembers().data ?? [];
  const claim = useClaim(c.id);
  const assign = useAssign(c.id);
  const resolve = useSetResolved(c.id);
  const send = useSendMessage(c.id);
  const stop = useStopAssistant(c.id);
  const stopFlow = useStopFlow(c.id);
  const snooze = useSnooze(c.id);
  const dateText = useDateText();
  // Spec 0069 §9: a WhatsApp conversation can call its customer.
  const whatsapp = useInbox(c.inboxId).data?.connection.provider === 'whatsapp';
  // The team's members come first in the owner picker, in their own group (spec 0019 §8).
  const teamName = useTeams().data?.find((team) => team.id === c.teamId)?.name;
  const inTeam = new Set((useTeamMembers(c.teamId ?? '').data ?? []).map((m) => m.userId));
  const others = members.filter((m) => m.userId !== me && m.userId !== c.assigneeId);
  const groups = [
    { label: teamName ?? '', people: teamName ? others.filter((m) => inTeam.has(m.userId)) : [] },
    {
      label: t('conversations.actions.members'),
      people: teamName ? others.filter((m) => !inTeam.has(m.userId)) : others,
    },
  ].filter((g) => g.people.length > 0);
  const error = claim.error ?? assign.error ?? resolve.error ?? snooze.error;
  const owner =
    c.assigneeId === null
      ? null
      : c.assigneeId === me
        ? t('conversations.actions.me')
        : (members.find((m) => m.userId === c.assigneeId)?.displayName ?? '');
  const resolved = c.status === 'resolved';
  const busy = claim.isPending || assign.isPending || resolve.isPending || stop.isPending || snooze.isPending;
  const snoozed = c.status === 'snoozed';
  const canManageKnowledge = useCan('knowledge.manage');
  const canApplySla = useCan('sla.apply');
  const now = useMinuteClock();
  const urgency = resolved ? null : slaUrgency(c.sla, now);

  return (
    <header className="flex flex-col gap-2 border-b p-3">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="md:hidden"
          aria-label={t('conversations.thread.back')}
          onClick={onBack}
        >
          <ArrowLeftIcon aria-hidden="true" />
        </Button>
        <h2 className="min-w-0 flex-1 truncate text-base font-semibold">
          <ContactName id={c.contactId} />
        </h2>
        {urgency ? <SlaChip urgency={urgency} now={now} /> : null}
        <Badge variant={resolved ? 'outline' : 'secondary'}>{t(`conversations.status.${c.status}`)}</Badge>
        {onContact ? (
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="lg:hidden"
            aria-label={t('conversations.thread.openContact')}
            onClick={onContact}
          >
            <UserRoundIcon aria-hidden="true" />
          </Button>
        ) : null}
      </div>
      {snoozed ? (
        <p className="text-xs text-muted-foreground" data-testid="snoozed-until">
          {c.snoozedUntil
            ? t('conversations.snooze.until', { date: dateText(c.snoozedUntil) })
            : t('conversations.snooze.untilReplyChip')}
        </p>
      ) : null}
      {c.tone && !resolved ? <ToneLine tone={c.tone} /> : null}
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-xs text-muted-foreground">
          {t('conversations.actions.owner')}: {owner ?? t('conversations.actions.nobody')}
        </span>
        <span className="flex-1" />
        {onShowActivity ? (
          <Button
            type="button"
            size="sm"
            variant={showActivity ? 'secondary' : 'ghost'}
            aria-pressed={showActivity === true}
            onClick={() => onShowActivity(!showActivity)}
          >
            <ActivityIcon aria-hidden="true" />
            {t('conversations.thread.showActivity')}
          </Button>
        ) : null}
        {whatsapp && !resolved ? <ConversationCallButton conversationId={c.id} /> : null}
        <ConversationSummaryButton
          conversationId={c.id}
          onSaveNote={(text) =>
            send.mutateAsync({
              kind: 'note',
              body: text,
              clientMessageId: crypto.randomUUID(),
              lastSeenSeq: c.lastSeq,
            })
          }
        />
        <ConversationFaqButton conversationId={c.id} canCreate={resolved && canManageKnowledge} />
        <ConversationSlaMenu conversationId={c.id} sla={c.sla} canApply={canApplySla} resolved={resolved} />
        {c.assigneeId === null && !resolved ? (
          <Button type="button" size="sm" disabled={busy} onClick={() => claim.mutate()}>
            <UserCheckIcon aria-hidden="true" />
            {t('conversations.actions.claim')}
          </Button>
        ) : null}
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button type="button" size="sm" variant="outline" disabled={busy}>
              {t('conversations.actions.assignTo')}
              <ChevronDownIcon aria-hidden="true" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {me && c.assigneeId !== me ? (
              <DropdownMenuItem onSelect={() => assign.mutate({ userId: me, version: c.version })}>
                {t('conversations.actions.assignToMe')}
              </DropdownMenuItem>
            ) : null}
            {c.assigneeId !== null ? (
              <DropdownMenuItem onSelect={() => assign.mutate({ userId: null, version: c.version })}>
                {t('conversations.actions.unassign')}
              </DropdownMenuItem>
            ) : null}
            {groups.map((g) => (
              <DropdownMenuGroup key={g.label} aria-label={g.label}>
                <DropdownMenuSeparator />
                <DropdownMenuLabel>{g.label}</DropdownMenuLabel>
                {g.people.map((m) => (
                  <DropdownMenuItem
                    key={m.userId}
                    onSelect={() => assign.mutate({ userId: m.userId, version: c.version })}
                  >
                    {m.displayName}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuGroup>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
        {resolved ? null : (
          <SnoozeMenu
            snoozed={snoozed}
            disabled={busy}
            onSnooze={(until) => snooze.mutate(until)}
            onUnsnooze={() => resolve.mutate({ resolved: false, version: c.version })}
          />
        )}
        <Button
          type="button"
          size="sm"
          variant="outline"
          disabled={busy}
          onClick={() =>
            resolve.mutate(
              { resolved: !resolved, version: c.version },
              { onSuccess: (conv) => (conv.status === 'resolved' ? onResolved?.() : undefined) },
            )
          }
        >
          {resolved ? <RotateCcwIcon aria-hidden="true" /> : <CheckIcon aria-hidden="true" />}
          {resolved ? t('conversations.actions.reopen') : t('conversations.actions.resolve')}
        </Button>
      </div>
      {c.assistant && !resolved ? (
        // The AI assistant answers the customer (spec 0048): a person can take it or stop it.
        <div
          role="status"
          className="flex flex-wrap items-center gap-2 rounded-md border border-primary/30 bg-primary/5 px-3 py-2 text-sm"
          data-testid="assistant-banner"
        >
          <BotIcon className="size-4 shrink-0" aria-hidden="true" />
          <span className="min-w-0 flex-1">{t('ai.thread.banner')}</span>
          <Button type="button" size="sm" disabled={busy} onClick={() => claim.mutate()}>
            {t('ai.thread.take')}
          </Button>
          <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => stop.mutate()}>
            {t('ai.thread.stop')}
          </Button>
        </div>
      ) : null}
      {c.flow && !resolved ? (
        // A conversation flow attends it (spec 0063): a person can take it or stop the flow.
        <div
          role="status"
          className="flex flex-wrap items-center gap-2 rounded-md border border-primary/30 bg-primary/5 px-3 py-2 text-sm"
          data-testid="flow-banner"
        >
          <WorkflowIcon className="size-4 shrink-0" aria-hidden="true" />
          <span className="min-w-0 flex-1">{t('flows.conversation.banner', { name: c.flow.name })}</span>
          <Button type="button" size="sm" disabled={busy || stopFlow.isPending} onClick={() => claim.mutate()}>
            {t('flows.conversation.take')}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={busy || stopFlow.isPending}
            onClick={() => stopFlow.mutate()}
          >
            {t('flows.conversation.stop')}
          </Button>
        </div>
      ) : null}
      {stopFlow.error ? <FormError message={t('flows.conversation.stopError')} /> : null}
      {stop.error ? <FormError message={t('ai.thread.stopError')} /> : null}
      {error ? <FormError message={errorMessage(t, error)} /> : null}
    </header>
  );
}

/** The customer's tone as the AI last read it (spec 0058 §9), with its reason in one line. */
function ToneLine({ tone }: { tone: ConversationTone }) {
  const { t } = useTranslation();
  const value = t(`ai.tone.values.${tone.value}`);
  const shown = tone.urgent ? t('ai.tone.withUrgent', { tone: value }) : value;
  return (
    <p
      className={cx(
        'text-xs',
        tone.urgent
          ? 'text-destructive'
          : tone.value === 'negative'
            ? 'text-warning-soft-foreground'
            : 'text-muted-foreground',
      )}
      data-testid="tone-line"
      title={t('ai.tone.hint')}
    >
      {tone.reason ? t('ai.tone.line', { tone: shown, reason: tone.reason }) : t('ai.tone.lineShort', { tone: shown })}
    </p>
  );
}
