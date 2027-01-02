import { Button } from '@omni/ui/components/button';
import { Skeleton } from '@omni/ui/components/skeleton';
import type { TFunction } from 'i18next';
import {
  AlertTriangleIcon,
  AtSignIcon,
  BookmarkPlusIcon,
  BotIcon,
  CheckCheckIcon,
  CheckCircle2Icon,
  CheckIcon,
  ClockIcon,
  ContactIcon,
  CopyIcon,
  FileIcon,
  FileTextIcon,
  FlameIcon,
  HelpCircleIcon,
  ImageIcon,
  type LucideIcon,
  MailIcon,
  MapPinIcon,
  MessageSquarePlusIcon,
  MicIcon,
  ReplyIcon,
  RotateCcwIcon,
  Share2Icon,
  SlidersHorizontalIcon,
  SmartphoneIcon,
  SmileIcon,
  StickyNoteIcon,
  Trash2Icon,
  UserIcon,
  UsersIcon,
  VideoIcon,
  WorkflowIcon,
  ZapIcon,
} from 'lucide-react';
import { lazy, type ReactNode, Suspense, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { RedactedMark } from '@/modules/privacy';

import { isAnswerableComment } from '../../domain/comments';
import type { Attachment, ContentType, Message, Quote } from '../../domain/conversation';
import { type Inline, parseMarkdown } from '../../domain/markdown';
import { splitMentions } from '../../domain/mentions';
import type { ReactionMode } from '../../domain/reactions';
import { type Activity, type ActivityKind, buildTimeline, dayName, type TimelineItem } from '../../domain/timeline';
import { type ActivityNames, activityText } from '../view-models/activity';
import { cx as cn } from '../view-models/classes';
import { useDateText } from '../view-models/dates';
import { CommentActions, CommentHeader, CommentReplyMark, type ThreadComments } from './comment-box';
import { LocationCard } from './location-card';
import { ChangeButtons, EditBox, EditedMark, RetractedToggle, type ThreadChanges } from './message-changes';
import { MessageFiles } from './message-files';
import { ChosenMark, OptionChips } from './message-options';
import { Reactions } from './reactions';
import { VirtualList } from './virtual-list';

// The viewer is only needed once someone opens an image (spec 0029 §9).
const ImageViewer = lazy(() => import('./image-viewer'));

/** Subject, sender and copies of a mail, above its text (spec 0035). */
function EmailHeader({ m }: { m: Message }) {
  const { t } = useTranslation();
  const e = m.email;
  if (!e) return null;
  const sender = e.fromName ? `${e.fromName} <${e.from}>` : e.from;
  return (
    <div className="mb-2 flex flex-col gap-0.5 border-b border-current/15 pb-2 text-xs" data-testid="email-header">
      <span className="flex items-center gap-1 text-sm font-semibold">
        <MailIcon className="size-3.5 shrink-0" aria-hidden="true" />
        {e.subject || t('email.noSubject')}
      </span>
      {e.from ? (
        <span className="opacity-80">
          {t('email.from')}: {sender}
        </span>
      ) : null}
      {e.cc.length > 0 ? (
        <span className="opacity-80">
          {t('email.cc')}: {e.cc.join(', ')}
        </span>
      ) : null}
      {e.bcc.length > 0 ? (
        <span className="opacity-80">
          {t('email.bcc')}: {e.bcc.join(', ')}
        </span>
      ) : null}
      {e.autoReply ? (
        <span className="font-medium" title={t('email.autoReplyHelp')}>
          {t('email.autoReply')}
        </span>
      ) : null}
      {e.bounce ? <span className="font-medium">{t('email.bounce')}</span> : null}
    </div>
  );
}

/** "Show original mail" and the frame the page draws, for a mail with HTML. */
function EmailOriginalToggle({ m, render }: { m: Message; render?: (m: Message) => ReactNode }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  if (!m.email?.hasHtml || !render) return null;
  return (
    <div className="mt-1">
      <button type="button" className="text-xs underline opacity-80" onClick={() => setOpen((o) => !o)}>
        {open ? t('email.hideOriginal') : t('email.showOriginal')}
      </button>
      {open ? render(m) : null}
    </div>
  );
}

/** Failures with a reason the agent can act on (specs 0021 and 0074); the rest say only that it failed. */
const FAILURE_REASONS = ['blocked', 'chat_not_found', 'files_not_shared', '100_2018047'] as const;
type FailureReason = (typeof FAILURE_REASONS)[number];
const isFailureReason = (code: string | null): code is FailureReason => FAILURE_REASONS.some((r) => r === code);

function Delivery({ m }: { m: Message }) {
  const { t } = useTranslation();
  if (m.kind === 'note' || m.direction !== 'outgoing' || m.deliveryStatus === 'none') return null;
  let label: string = t(`conversations.delivery.${m.deliveryStatus}`);
  if (m.deliveryStatus === 'failed' && isFailureReason(m.failureCode)) {
    label = `${label}: ${t(`conversations.failure.${m.failureCode}`)}`;
  }
  const Icon =
    m.deliveryStatus === 'pending'
      ? ClockIcon
      : m.deliveryStatus === 'failed' || m.deliveryStatus === 'unknown'
        ? AlertTriangleIcon
        : m.deliveryStatus === 'sent'
          ? CheckIcon
          : CheckCheckIcon;
  return (
    <span className={cn('inline-flex items-center gap-1', m.deliveryStatus === 'failed' && 'text-destructive')}>
      <Icon className="size-3" aria-hidden="true" />
      {label}
    </span>
  );
}

const CONTENT_ICONS: Partial<Record<ContentType, LucideIcon>> = {
  image: ImageIcon,
  audio: MicIcon,
  video: VideoIcon,
  document: FileIcon,
  sticker: SmileIcon,
  location: MapPinIcon,
  contacts: ContactIcon,
  unsupported: HelpCircleIcon,
  template: FileTextIcon,
  share: Share2Icon,
  story_mention: AtSignIcon,
  story_reply: ReplyIcon,
  deleted: Trash2Icon,
};

/** Kinds whose label shows even beside their file (spec 0051): the file alone does not say it. */
const LABEL_WITH_FILES: ReadonlySet<ContentType> = new Set(['story_mention', 'story_reply', 'share']);

/**
 * What a message carries when it is not plain text (spec 0020): a label with its kind, for what
 * Omni does not draw itself (stickers, contacts, a template, or a file the backend did not list).
 */
function ContentLabel({ m, people, me }: { m: Message; people?: ReadonlyMap<string, string>; me?: string | null }) {
  const { t } = useTranslation();
  const Icon = CONTENT_ICONS[m.contentType];
  if (!Icon) return null;
  let label: string =
    m.contentType === 'template'
      ? t('conversations.content.templateNamed', { name: m.templateName ?? '' })
      : t(`conversations.content.${m.contentType as Exclude<ContentType, 'text' | 'template'>}`);
  // Taken back by the team (spec 0055): who did it, as the thread names people.
  if (m.contentType === 'deleted' && !m.deletedByContact && m.direction === 'outgoing') {
    const by = m.deletedBy ?? null;
    label =
      by !== null && by === me
        ? t('conversations.changes.deletedByYou')
        : by !== null && people?.get(by)
          ? t('conversations.changes.deletedBy', { name: people.get(by) })
          : t('conversations.changes.deletedByTeam');
  }
  return (
    <span className="mb-1 flex items-center gap-1 text-xs font-medium opacity-80">
      <Icon className="size-3" aria-hidden="true" />
      {label}
    </span>
  );
}

interface FileProps {
  /** Names of the company's people by id, to highlight a note's mentions (spec 0030). */
  people?: ReadonlyMap<string, string>;
  tilesUrl: string;
  settingsLink?: ReactNode;
  onOpenImage: (images: Attachment[], index: number) => void;
  /** Draws the original of a mail (spec 0035); the page owns its data. */
  emailOriginal?: (m: Message) => ReactNode;
  /** Drawn under a ready audio or image: what the AI read from it (spec 0054). */
  fileExtra?: (file: Attachment) => ReactNode;
}

/** The text of a message; a note shows the people it mentions highlighted. */
function Body({ m, people }: { m: Message; people?: ReadonlyMap<string, string> }) {
  if (m.format === 'markdown' && m.kind !== 'note') return <MarkdownBody text={m.body} />;
  if (m.kind !== 'note' || m.mentionIds.length === 0 || !people) return <>{m.body}</>;
  const names = m.mentionIds.map((id) => people.get(id) ?? '');
  return (
    <>
      {splitMentions(m.body, names).map((part, i) =>
        part.mention ? (
          // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one text never move.
          <mark key={i} className="rounded bg-primary/15 px-0.5 font-medium text-foreground">
            {part.text}
          </mark>
        ) : (
          // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one text never move.
          <span key={i}>{part.text}</span>
        ),
      )}
    </>
  );
}

/** Inline marks of a Markdown body, drawn as elements (never as HTML). */
function Inlines({ nodes }: { nodes: readonly Inline[] }) {
  return (
    <>
      {nodes.map((n, i) => {
        switch (n.t) {
          case 'text':
            // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one text never move.
            return <span key={i}>{n.v}</span>;
          case 'br':
            // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one text never move.
            return <br key={i} />;
          case 'code':
            return (
              // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one text never move.
              <code key={i} className="rounded bg-foreground/10 px-1 font-mono text-[0.85em]">
                {n.v}
              </code>
            );
          case 'link':
            return (
              <a
                // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one text never move.
                key={i}
                href={n.href}
                target="_blank"
                rel="noopener noreferrer nofollow"
                className="underline underline-offset-2"
              >
                <Inlines nodes={n.c} />
              </a>
            );
          case 'strong':
            return (
              // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one text never move.
              <strong key={i} className="font-semibold">
                <Inlines nodes={n.c} />
              </strong>
            );
          case 'em':
            return (
              // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one text never move.
              <em key={i}>
                <Inlines nodes={n.c} />
              </em>
            );
          default:
            return (
              // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one text never move.
              <del key={i}>
                <Inlines nodes={n.c} />
              </del>
            );
        }
      })}
    </>
  );
}

/** A body written in the composer's Markdown (spec 0039): paragraphs, lists and code. */
export function MarkdownBody({ text }: { text: string }) {
  const blocks = useMemo(() => parseMarkdown(text), [text]);
  return (
    <div className="flex flex-col gap-2 whitespace-normal">
      {blocks.map((b, i) => {
        if (b.t === 'pre') {
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: the blocks of one text never move.
            <pre key={i} className="overflow-x-auto rounded bg-foreground/10 p-2 font-mono text-xs whitespace-pre">
              {b.v}
            </pre>
          );
        }
        if (b.t === 'ul' || b.t === 'ol') {
          const items = b.items.map((item, j) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: the items of one list never move.
            <li key={j}>
              <Inlines nodes={item} />
            </li>
          ));
          return b.t === 'ul' ? (
            // biome-ignore lint/suspicious/noArrayIndexKey: the blocks of one text never move.
            <ul key={i} className="list-disc pl-5">
              {items}
            </ul>
          ) : (
            // biome-ignore lint/suspicious/noArrayIndexKey: the blocks of one text never move.
            <ol key={i} start={b.start} className="list-decimal pl-5">
              {items}
            </ol>
          );
        }
        return (
          // biome-ignore lint/suspicious/noArrayIndexKey: the blocks of one text never move.
          <p key={i}>
            <Inlines nodes={b.c} />
          </p>
        );
      })}
    </div>
  );
}

const ACTIVITY_ICONS: Partial<Record<ActivityKind, LucideIcon>> = {
  created: MessageSquarePlusIcon,
  resolved: CheckCircle2Icon,
  reopened: RotateCcwIcon,
  claimed: UserIcon,
  assigned: UserIcon,
  transferred: UserIcon,
  unassigned: UserIcon,
  auto_assigned: UserIcon,
  returned_to_queue: UserIcon,
  team_changed: UsersIcon,
  macro_applied: ZapIcon,
  snoozed: ClockIcon,
  automation_applied: WorkflowIcon,
  attributes_changed: SlidersHorizontalIcon,
  assistant_started: BotIcon,
  assistant_handoff: BotIcon,
  assistant_stopped: BotIcon,
  tone_priority_raised: FlameIcon,
  flow_started: WorkflowIcon,
  flow_ended: WorkflowIcon,
  assistant_action: BotIcon,
};

/** Something that happened to the conversation (spec 0039): a small centred line between the messages. */
function ActivityLine({ a, names }: { a: Activity; names: ActivityNames }) {
  const { t } = useTranslation();
  const date = useDateText();
  const Icon = ACTIVITY_ICONS[a.kind] ?? WorkflowIcon;
  return (
    <p className="flex items-center justify-center gap-1 px-4 pb-3 text-center text-xs text-muted-foreground">
      <Icon className="size-3 shrink-0" aria-hidden="true" />
      {activityText(t, a, names)} · <time dateTime={a.at.toISOString()}>{date(a.at)}</time>
    </p>
  );
}

/** The calendar day of a moment where the person is: what the separators compare. */
export function localDay(d: Date): string {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${y}-${m}-${day}`;
}

function useDayLabel() {
  const { t, i18n } = useTranslation();
  return (day: Date) => {
    const now = new Date();
    const yesterday = new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1);
    const name = dayName(localDay(day), localDay(now), localDay(yesterday));
    if (name !== 'date') return t(`conversations.thread.${name}`);
    return new Intl.DateTimeFormat(i18n.language, {
      weekday: 'long',
      day: 'numeric',
      month: 'long',
      ...(day.getFullYear() === now.getFullYear() ? {} : { year: 'numeric' }),
    }).format(day);
  };
}

function DayPill({ label }: { label: string }) {
  return (
    <span className="rounded-full border bg-background px-2.5 py-0.5 text-xs font-medium text-muted-foreground shadow-sm">
      {label}
    </span>
  );
}

function DaySeparator({ day }: { day: Date }) {
  const label = useDayLabel()(day);
  return (
    <div className="flex items-center gap-3 px-4 py-3">
      <span aria-hidden="true" className="h-px flex-1 bg-border" />
      <time dateTime={localDay(day)}>
        <DayPill label={label} />
      </time>
      <span aria-hidden="true" className="h-px flex-1 bg-border" />
    </div>
  );
}

interface MessageActions {
  onCopy: (m: Message) => void;
  /** Opens "save as canned reply" with the message's text; absent when the person cannot. */
  onSaveReply?: (m: Message) => void;
  /** What a reaction to the message is (spec 0045), and sending one; absent shows reactions read-only. */
  reactions?: ThreadReactions;
  /** Answers the message from the composer (spec 0055); absent hides «Responder». */
  onReply?: (m: Message) => void;
  /** Brings a quoted message into view. */
  onJump: (id: string) => void;
  /** Editar and Borrar (spec 0055); absent hides them. */
  changes?: ThreadChanges;
  /** Answering and hiding comments of posts (spec 0061); absent shows them read-only. */
  comments?: ThreadComments;
}

/** Reactions in the thread (spec 0045): the page decides what a reaction to each message is. */
export interface ThreadReactions {
  mode: (m: Message) => ReactionMode;
  onReact: (m: Message, emoji: string) => void;
}

type Sender = Pick<Message, 'senderType' | 'senderId' | 'senderLabel'>;

/** Who wrote a message, as the thread names it. */
export function senderName(
  t: TFunction,
  m: Sender,
  people: ReadonlyMap<string, string> | undefined,
  me: string | null | undefined,
): string {
  if (m.senderType === 'contact') return t('conversations.thread.contact');
  if (m.senderType === 'system') return t('conversations.thread.system');
  if (m.senderType === 'assistant') return m.senderLabel ?? t('ai.thread.assistant');
  if (m.senderType === 'channel') return t('conversations.thread.channel');
  if (m.senderType !== 'automation') {
    if (m.senderId !== null && m.senderId === me) return t('conversations.thread.you');
    return (m.senderId ? people?.get(m.senderId) : undefined) || t('conversations.activity.someone');
  }
  if (m.senderLabel === 'greeting') return t('automations.thread.greeting');
  if (m.senderLabel === 'out_of_office') return t('automations.thread.out_of_office');
  if (m.senderLabel === 'auto_resolve') return t('automations.thread.auto_resolve');
  if (m.senderLabel === 'csat') return t('csat.thread.sender');
  // Spec 0059: a campaign's message and the reply to an opt-out word.
  if (m.senderLabel === 'consent') return t('campaigns.thread.consent');
  if (m.senderLabel?.startsWith('campaign:')) return t('campaigns.thread.sender', { name: m.senderLabel.slice(9) });
  return m.senderLabel ?? t('automations.thread.automatic');
}

/** The quoted message on top of a bubble (spec 0055); a click brings it into view. */
function QuoteBlock({
  quote,
  people,
  me,
  mine,
  onJump,
}: {
  quote: Quote;
  people?: ReadonlyMap<string, string>;
  me?: string | null;
  mine: boolean;
  onJump: (id: string) => void;
}) {
  const { t } = useTranslation();
  const cls = cn(
    'mb-1 block w-full rounded-md border-l-4 px-2 py-1 text-left text-xs',
    mine ? 'border-primary-foreground/60 bg-primary-foreground/10' : 'border-primary/60 bg-background/60',
  );
  if (!quote.available) {
    return <span className={cn(cls, 'italic opacity-80')}>{t('conversations.thread.quoteUnavailable')}</span>;
  }
  const name = senderName(t, quote, people, me);
  return (
    <button
      type="button"
      className={cls}
      aria-label={t('conversations.thread.goToQuoted', { name })}
      onClick={() => onJump(quote.messageId)}
    >
      <span className="block font-medium">{name}</span>
      <span className="line-clamp-2 opacity-80">{quote.excerpt || t('conversations.thread.quoteFile')}</span>
    </button>
  );
}

function Bubble({
  m,
  first,
  files,
  actions,
  me,
  focused = false,
}: {
  m: Message;
  /** The first message of its group: it carries the author's name (spec 0039 §9). */
  first: boolean;
  files: FileProps;
  actions: MessageActions;
  me?: string | null;
  focused?: boolean;
}) {
  const { t } = useTranslation();
  const date = useDateText();
  const { i18n } = useTranslation();
  const mine = m.direction === 'outgoing';
  const note = m.kind === 'note';
  const who = senderName(t, m, files.people, me);
  const hasText = m.body.trim() !== '' && !m.location;
  const time = new Intl.DateTimeFormat(i18n.language, { hour: 'numeric', minute: '2-digit' }).format(m.createdAt);
  const [editing, setEditing] = useState(false);
  const deleted = Boolean(m.deletedAt) || m.contentType === 'deleted';
  const changes = actions.changes;
  const changeable =
    !deleted &&
    changes !== undefined &&
    (changes.canEdit(m) || changes.canDelete(m) || changes.onStartRedact !== undefined);
  const replyable = !deleted && actions.onReply !== undefined;
  return (
    <div
      className={cn(
        'group/msg flex flex-col gap-1 px-4',
        first ? 'pt-2 pb-1' : 'pb-1',
        mine ? 'items-end' : 'items-start',
      )}
    >
      {first ? (
        <span className={cn('px-1 text-xs font-medium text-muted-foreground', mine && 'text-right')}>{who}</span>
      ) : (
        <span className="sr-only">{who}</span>
      )}
      <div className={cn('flex max-w-[85%] items-start gap-1', mine ? 'flex-row-reverse' : 'flex-row')}>
        <div
          className={cn(
            'min-w-0 whitespace-pre-wrap break-words rounded-xl border px-3 py-2 text-sm',
            note
              ? 'border-dashed bg-private text-private-foreground'
              : mine
                ? 'border-transparent bg-primary text-primary-foreground'
                : 'bg-muted',
            focused && 'ring-2 ring-yellow-400 ring-offset-2 ring-offset-background',
          )}
          data-focused={focused || undefined}
        >
          {m.senderType === 'assistant' ? (
            <span className="mb-1 flex items-center gap-1 text-xs font-medium opacity-80">
              <BotIcon className="size-3" aria-hidden="true" />
              {t('ai.thread.assistant')}
            </span>
          ) : null}
          {m.senderType === 'channel' ? (
            <span className="mb-1 flex items-center gap-1 text-xs font-medium opacity-80">
              <SmartphoneIcon className="size-3" aria-hidden="true" />
              {t('conversations.thread.fromProviderApp')}
            </span>
          ) : null}
          {m.senderType === 'automation' ? (
            <span className="mb-1 flex items-center gap-1 text-xs font-medium opacity-80">
              <WorkflowIcon className="size-3" aria-hidden="true" />
              {t('automations.thread.automatic')}
            </span>
          ) : null}
          {note ? (
            <span className="mb-1 flex items-center gap-1 text-xs font-medium">
              <StickyNoteIcon className="size-3" aria-hidden="true" />
              {t('conversations.thread.note')}
            </span>
          ) : null}
          <CommentHeader m={m} />
          {m.commentReply ? <CommentReplyMark kind={m.commentReply} /> : null}
          {m.chosenOption ? <ChosenMark chosen={m.chosenOption} /> : null}
          {m.replyTo ? (
            <QuoteBlock quote={m.replyTo} people={files.people} me={me} mine={mine && !note} onJump={actions.onJump} />
          ) : null}
          <EmailHeader m={m} />
          {(m.attachments.length === 0 && !m.location) || LABEL_WITH_FILES.has(m.contentType) ? (
            <ContentLabel m={m} people={files.people} me={me} />
          ) : null}
          <MessageFiles
            files={m.attachments}
            onOpenImage={files.onOpenImage}
            settingsLink={files.settingsLink}
            fileExtra={files.fileExtra}
          />
          {m.location ? (
            <LocationCard location={m.location} tilesUrl={files.tilesUrl} />
          ) : editing && changes ? (
            <EditBox m={m} onSave={(body) => changes.onEdit(m, body)} onCancel={() => setEditing(false)} />
          ) : (
            // The body of a location is only its name and address as text: the card already shows them.
            <Body m={m} people={files.people} />
          )}
          {m.deletedByContact && changes?.seesRetracted && changes.versions ? (
            <RetractedToggle m={m} render={changes.versions} />
          ) : null}
          {m.contentType === 'unsupported' ? (
            <span className="block text-xs opacity-80">{t('conversations.content.unsupportedHelp')}</span>
          ) : null}
          {m.options ? <OptionChips options={m.options} /> : null}
          <EmailOriginalToggle m={m} render={files.emailOriginal} />
        </div>
        {(hasText || replyable || changeable) && !editing ? (
          <fieldset
            aria-label={t('conversations.thread.messageActions')}
            className="m-0 flex shrink-0 gap-0.5 border-0 p-0 opacity-0 transition-opacity group-hover/msg:opacity-100 focus-within:opacity-100"
          >
            {replyable ? (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="size-7"
                aria-label={t('conversations.thread.reply')}
                title={t('conversations.thread.reply')}
                onClick={() => actions.onReply?.(m)}
              >
                <ReplyIcon aria-hidden="true" />
              </Button>
            ) : null}
            {hasText ? (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="size-7"
                aria-label={t('conversations.thread.copy')}
                title={t('conversations.thread.copy')}
                onClick={() => actions.onCopy(m)}
              >
                <CopyIcon aria-hidden="true" />
              </Button>
            ) : null}
            {actions.onSaveReply && !note && hasText ? (
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className="size-7"
                aria-label={t('conversations.thread.saveReply')}
                title={t('conversations.thread.saveReply')}
                onClick={() => actions.onSaveReply?.(m)}
              >
                <BookmarkPlusIcon aria-hidden="true" />
              </Button>
            ) : null}
            {changeable && changes ? (
              <ChangeButtons m={m} changes={changes} onStartEdit={() => setEditing(true)} />
            ) : null}
          </fieldset>
        ) : null}
      </div>
      <Reactions
        reactions={m.reactions ?? []}
        mode={actions.reactions ? actions.reactions.mode(m) : null}
        me={me}
        people={files.people}
        mine={mine}
        onReact={actions.reactions ? (emoji) => actions.reactions?.onReact(m, emoji) : undefined}
      />
      {actions.comments && isAnswerableComment(m) ? (
        <CommentActions m={m} now={new Date()} formatDate={date} comments={actions.comments} />
      ) : null}
      <span className="flex items-center gap-2 px-1 text-[11px] text-muted-foreground">
        <time dateTime={m.createdAt.toISOString()} title={date(m.createdAt)}>
          {time}
        </time>
        <EditedMark m={m} render={changes?.versions} />
        <RedactedMark kinds={m.redactions ?? []} />
        <Delivery m={m} />
      </span>
    </div>
  );
}

function itemKey(x: TimelineItem): string {
  if (x.kind === 'day') return x.key;
  return x.kind === 'message' ? x.m.id : `activity-${x.a.id}`;
}

export function Thread({
  messages,
  loading,
  hasOlder,
  loadingOlder,
  onOlder,
  tilesUrl = '',
  settingsLink,
  people,
  teams,
  me,
  activity = [],
  showActivity = true,
  focusId,
  emailOriginal,
  onSaveReply,
  reactions,
  onReply,
  fileExtra,
  changes,
  comments,
}: {
  messages: readonly Message[];
  loading: boolean;
  hasOlder: boolean;
  loadingOlder: boolean;
  onOlder: () => void;
  /** Tile template for location maps; empty shows locations without a map. */
  tilesUrl?: string;
  /** Link to the inbox settings, shown with a file the inbox did not accept; only for admins. */
  settingsLink?: ReactNode;
  /** Names of the company's people by id, for the mentions of notes (spec 0030) and the activity. */
  people?: ReadonlyMap<string, string>;
  /** Names of the company's teams by id, for the activity (spec 0039). */
  teams?: ReadonlyMap<string, string>;
  /** Who reads: their own messages and actions say "you". */
  me?: string | null;
  /** What happened to the conversation, shown between the messages (spec 0031, 0039). */
  activity?: readonly Activity[];
  /** Whether the activity lines show ("Mostrar actividad", spec 0039). */
  showActivity?: boolean;
  /** A message to bring into view and mark for a moment, from a search result (spec 0032). */
  focusId?: string;
  /** Draws the original of a mail with HTML (spec 0035); without it, only the text shows. */
  emailOriginal?: (m: Message) => ReactNode;
  /** "Save as canned reply" on a message (spec 0039); absent hides the action. */
  onSaveReply?: (body: string) => void;
  /** Reacting to messages (spec 0045); absent shows the reactions without the button. */
  reactions?: ThreadReactions;
  /** «Responder» on a message (spec 0055); absent hides it. */
  onReply?: (m: Message) => void;
  /** Drawn under a ready audio or image: what the AI read from it (spec 0054). */
  fileExtra?: (file: Attachment) => ReactNode;
  /** Editing and deleting messages (spec 0055); absent hides both. */
  changes?: ThreadChanges;
  /** Answering and hiding comments of posts (spec 0061); absent shows them read-only. */
  comments?: ThreadComments;
}) {
  const { t } = useTranslation();
  const dayLabel = useDayLabel();
  const [viewing, setViewing] = useState<{ images: Attachment[]; index: number } | null>(null);
  const [notice, setNotice] = useState('');
  // A quote clicked brings its message into view and marks it, like a search result.
  const [jump, setJump] = useState<{ id: string; at: number } | null>(null);
  useEffect(() => {
    if (!jump) return;
    const timer = setTimeout(() => setJump(null), 2000);
    return () => clearTimeout(timer);
  }, [jump]);
  const files: FileProps = {
    people,
    tilesUrl,
    settingsLink,
    onOpenImage: (images, index) => setViewing({ images, index }),
    emailOriginal,
    fileExtra,
  };
  const actions: MessageActions = {
    onCopy: (m) => {
      const done = () => setNotice(t('conversations.thread.copied'));
      const failed = () => setNotice(t('conversations.thread.copyFailed'));
      if (!navigator.clipboard) return failed();
      navigator.clipboard.writeText(m.body).then(done, failed);
    },
    onSaveReply: onSaveReply ? (m) => onSaveReply(m.body) : undefined,
    reactions,
    onReply,
    onJump: (id) => setJump({ id, at: Date.now() }),
    changes,
    comments,
  };
  const names: ActivityNames = { people, teams, me };
  const items = useMemo(
    () => buildTimeline(messages, showActivity ? activity : [], hasOlder, localDay),
    [messages, activity, showActivity, hasOlder],
  );
  if (loading) {
    return (
      <div className="flex flex-1 flex-col gap-3 p-4" aria-busy="true">
        <Skeleton className="h-10 w-2/3" />
        <Skeleton className="ml-auto h-10 w-1/2" />
        <Skeleton className="h-10 w-3/5" />
      </div>
    );
  }
  if (messages.length === 0) {
    return (
      <div className="min-h-0 flex-1 p-4">
        {hasOlder ? <OlderButton disabled={loadingOlder} onClick={onOlder} /> : null}
        <p className="text-center text-sm text-muted-foreground">{t('conversations.thread.empty')}</p>
      </div>
    );
  }
  // A message an agent just wrote shows even when the thread was scrolled up.
  const newest = messages[messages.length - 1];
  const sent = newest?.senderType === 'user' ? newest.id : undefined;
  return (
    <>
      <VirtualList
        role="log"
        label={t('conversations.thread.messages')}
        items={items}
        itemKey={itemKey}
        estimate={64}
        stickToEnd
        focusKey={jump && messages.some((m) => m.id === jump.id) ? `${jump.id}` : focusId}
        revealEnd={sent}
        header={hasOlder ? <OlderButton disabled={loadingOlder} onClick={onOlder} /> : undefined}
        overlay={(start) => {
          // The day of the first row in view stays at the top while its own separator is scrolled past.
          for (let i = Math.min(start, items.length - 1); i >= 0; i--) {
            const x = items[i];
            if (x?.kind === 'day') return i < start ? <DayPill label={dayLabel(x.day)} /> : null;
          }
          return null;
        }}
        render={(x) =>
          x.kind === 'day' ? (
            <DaySeparator day={x.day} />
          ) : x.kind === 'message' ? (
            <Bubble
              m={x.m}
              first={x.first}
              files={files}
              actions={actions}
              me={me}
              focused={x.m.id === (jump?.id ?? focusId)}
            />
          ) : (
            <ActivityLine a={x.a} names={names} />
          )
        }
      />
      {notice ? (
        <p role="status" className="sr-only">
          {notice}
        </p>
      ) : null}
      {viewing ? (
        <Suspense fallback={null}>
          <ImageViewer
            images={viewing.images}
            index={viewing.index}
            onIndex={(index) => setViewing({ ...viewing, index })}
            onClose={() => setViewing(null)}
          />
        </Suspense>
      ) : null}
    </>
  );
}

function OlderButton({ disabled, onClick }: { disabled: boolean; onClick: () => void }) {
  const { t } = useTranslation();
  return (
    <div className="p-3 text-center">
      <Button type="button" size="sm" variant="ghost" disabled={disabled} onClick={onClick}>
        {t('conversations.thread.older')}
      </Button>
    </div>
  );
}
