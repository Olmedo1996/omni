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
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { ContentType, Message } from '../../domain/conversation';
import { cx as cn } from '../view-models/classes';
import { useDateText } from '../view-models/dates';
import { VirtualList } from './virtual-list';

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
 * What a message carries when it is not plain text (spec 0020): a label with its kind. Attachments
 * are not downloaded yet, so the card says where to see them.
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

const ATTACHMENTS: readonly ContentType[] = ['image', 'audio', 'video', 'document', 'sticker'];

function Bubble({ m }: { m: Message }) {
  const { t } = useTranslation();
  const date = useDateText();
  const mine = m.direction === 'outgoing';
  const note = m.kind === 'note';
  const who =
    m.senderType === 'contact'
      ? t('conversations.thread.contact')
      : m.senderType === 'system'
        ? t('conversations.thread.system')
        : t('conversations.thread.you');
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
        )}
      >
        {note ? (
          <span className="mb-1 flex items-center gap-1 text-xs font-medium">
            <StickyNoteIcon className="size-3" aria-hidden="true" />
            {t('conversations.thread.note')}
          </span>
        ) : null}
        <ContentLabel m={m} />
        {m.body}
        {m.contentType === 'unsupported' ? (
          <span className="block text-xs opacity-80">{t('conversations.content.unsupportedHelp')}</span>
        ) : null}
        {ATTACHMENTS.includes(m.contentType) ? (
          <span className="block text-xs opacity-80">{t('conversations.content.attachmentHelp')}</span>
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
}: {
  messages: readonly Message[];
  loading: boolean;
  hasOlder: boolean;
  loadingOlder: boolean;
  onOlder: () => void;
}) {
  const { t } = useTranslation();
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
    <VirtualList
      role="log"
      label={t('conversations.thread.messages')}
      items={messages}
      itemKey={(m) => m.id}
      estimate={64}
      stickToEnd
      header={hasOlder ? <OlderButton disabled={loadingOlder} onClick={onOlder} /> : undefined}
      render={(m) => <Bubble m={m} />}
    />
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
