import { Button } from '@omni/ui/components/button';
import { Skeleton } from '@omni/ui/components/skeleton';
import {
  AlertTriangleIcon,
  CheckCheckIcon,
  CheckIcon,
  ClockIcon,
  ContactIcon,
  FileIcon,
  FileTextIcon,
  HelpCircleIcon,
  ImageIcon,
  type LucideIcon,
  MapPinIcon,
  MicIcon,
  SmileIcon,
  StickyNoteIcon,
  VideoIcon,
  WorkflowIcon,
} from 'lucide-react';
import { lazy, type ReactNode, Suspense, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { Attachment, AutomationLine, ContentType, Message } from '../../domain/conversation';
import { splitMentions } from '../../domain/mentions';
import { cx as cn } from '../view-models/classes';
import { useDateText } from '../view-models/dates';
import { LocationCard } from './location-card';
import { MessageFiles } from './message-files';
import { VirtualList } from './virtual-list';

// The viewer is only needed once someone opens an image (spec 0029 §9).
const ImageViewer = lazy(() => import('./image-viewer'));

/** Failures with a reason the agent can act on (spec 0021); the rest say only that it failed. */
const FAILURE_REASONS = ['blocked', 'chat_not_found'] as const;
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
};

/**
 * What a message carries when it is not plain text (spec 0020): a label with its kind, for what
 * Omni does not draw itself (stickers, contacts, a template, or a file the backend did not list).
 */
function ContentLabel({ m }: { m: Message }) {
  const { t } = useTranslation();
  const Icon = CONTENT_ICONS[m.contentType];
  if (!Icon) return null;
  const label =
    m.contentType === 'template'
      ? t('conversations.content.templateNamed', { name: m.templateName ?? '' })
      : t(`conversations.content.${m.contentType as Exclude<ContentType, 'text' | 'template'>}`);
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
}

/** The text of a message; a note shows the people it mentions highlighted. */
function Body({ m, people }: { m: Message; people?: ReadonlyMap<string, string> }) {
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

/** A rule acted on the conversation (spec 0031): a centred line between the messages. */
function Line({ line }: { line: AutomationLine }) {
  const { t } = useTranslation();
  const date = useDateText();
  return (
    <p className="flex items-center justify-center gap-1 px-4 pb-3 text-center text-xs text-muted-foreground">
      <WorkflowIcon className="size-3" aria-hidden="true" />
      {t('automations.thread.line', { name: line.rule })} ·{' '}
      <time dateTime={line.at.toISOString()}>{date(line.at)}</time>
    </p>
  );
}

type Item = { kind: 'message'; m: Message } | { kind: 'line'; line: AutomationLine };

/**
 * The messages with the lines of rules between them, by time. A line older than the oldest
 * message loaded waits until that page is loaded.
 */
export function interleave(messages: readonly Message[], lines: readonly AutomationLine[], hasOlder: boolean): Item[] {
  const oldest = messages[0]?.createdAt.getTime() ?? 0;
  const pending = lines
    .filter((l) => !hasOlder || l.at.getTime() >= oldest)
    .sort((a, b) => a.at.getTime() - b.at.getTime());
  const out: Item[] = [];
  let i = 0;
  for (const m of messages) {
    while (i < pending.length && (pending[i] as AutomationLine).at.getTime() < m.createdAt.getTime()) {
      out.push({ kind: 'line', line: pending[i] as AutomationLine });
      i++;
    }
    out.push({ kind: 'message', m });
  }
  for (; i < pending.length; i++) out.push({ kind: 'line', line: pending[i] as AutomationLine });
  return out;
}

function Bubble({ m, files, focused = false }: { m: Message; files: FileProps; focused?: boolean }) {
  const { t } = useTranslation();
  const date = useDateText();
  const mine = m.direction === 'outgoing';
  const note = m.kind === 'note';
  const who =
    m.senderType === 'contact'
      ? t('conversations.thread.contact')
      : m.senderType === 'system'
        ? t('conversations.thread.system')
        : m.senderType !== 'automation'
          ? t('conversations.thread.you')
          : m.senderLabel === 'greeting'
            ? t('automations.thread.greeting')
            : m.senderLabel === 'out_of_office'
              ? t('automations.thread.out_of_office')
              : (m.senderLabel ?? t('automations.thread.automatic'));
  return (
    <div className={cn('flex flex-col gap-1 px-4 pb-3', mine ? 'items-end' : 'items-start')}>
      <div
        className={cn(
          'max-w-[85%] whitespace-pre-wrap break-words rounded-lg border px-3 py-2 text-sm',
          note
            ? 'border-dashed bg-amber-50 text-amber-950 dark:bg-amber-950/30 dark:text-amber-100'
            : mine
              ? 'bg-primary text-primary-foreground'
              : 'bg-muted',
          focused && 'ring-2 ring-yellow-400 ring-offset-2 ring-offset-background',
        )}
        data-focused={focused || undefined}
      >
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
        {m.attachments.length === 0 && !m.location ? <ContentLabel m={m} /> : null}
        <MessageFiles files={m.attachments} onOpenImage={files.onOpenImage} settingsLink={files.settingsLink} />
        {m.location ? (
          <LocationCard location={m.location} tilesUrl={files.tilesUrl} />
        ) : (
          // The body of a location is only its name and address as text: the card already shows them.
          <Body m={m} people={files.people} />
        )}
        {m.contentType === 'unsupported' ? (
          <span className="block text-xs opacity-80">{t('conversations.content.unsupportedHelp')}</span>
        ) : null}
      </div>
      <span className="flex items-center gap-2 text-xs text-muted-foreground">
        {who} · <time dateTime={m.createdAt.toISOString()}>{date(m.createdAt)}</time>
        <Delivery m={m} />
      </span>
    </div>
  );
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
  lines = [],
  focusId,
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
  /** Names of the company's people by id, for the mentions of notes (spec 0030). */
  people?: ReadonlyMap<string, string>;
  /** The rules that acted on the conversation, shown between the messages (spec 0031). */
  lines?: readonly AutomationLine[];
  /** A message to bring into view and mark for a moment, from a search result (spec 0032). */
  focusId?: string;
}) {
  const { t } = useTranslation();
  const [viewing, setViewing] = useState<{ images: Attachment[]; index: number } | null>(null);
  const files: FileProps = {
    people,
    tilesUrl,
    settingsLink,
    onOpenImage: (images, index) => setViewing({ images, index }),
  };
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
  return (
    <>
      <VirtualList
        role="log"
        label={t('conversations.thread.messages')}
        items={interleave(messages, lines, hasOlder)}
        itemKey={(x) => (x.kind === 'message' ? x.m.id : `line-${x.line.id}`)}
        estimate={64}
        stickToEnd
        focusKey={focusId}
        header={hasOlder ? <OlderButton disabled={loadingOlder} onClick={onOlder} /> : undefined}
        render={(x) =>
          x.kind === 'message' ? <Bubble m={x.m} files={files} focused={x.m.id === focusId} /> : <Line line={x.line} />
        }
      />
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
