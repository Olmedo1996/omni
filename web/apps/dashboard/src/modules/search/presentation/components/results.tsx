import { Badge } from '@omni/ui/components/badge';
import { Link } from '@tanstack/react-router';
import { FileIcon, UserIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { ChannelIcon } from '@/modules/conversations';

import type { ContactHit, ConversationHit, MessageHit } from '../../domain/search';
import { Highlighted } from './highlighted';

export interface InboxLabel {
  name: string;
  provider: string | undefined;
}

const row =
  'flex w-full gap-3 rounded-lg px-3 py-2.5 text-left outline-none hover:bg-muted focus-visible:bg-muted focus-visible:ring-2 focus-visible:ring-ring';

/** A message that matched: who wrote it, the snippet with the words marked and its conversation. */
export function MessageRow({ hit, inbox, when }: { hit: MessageHit; inbox: InboxLabel | undefined; when: string }) {
  const { t } = useTranslation();
  const author =
    hit.kind === 'note'
      ? t('search.message.note')
      : hit.senderType === 'automation'
        ? hit.senderLabel || t('search.message.automation')
        : hit.senderType === 'user'
          ? t('search.message.agent')
          : hit.contactName || t('search.message.contact');
  return (
    <Link
      to="/c/$conversationId"
      params={{ conversationId: hit.conversationId }}
      search={{ msg: hit.id }}
      className={row}
      data-result
    >
      <ChannelIcon provider={inbox?.provider} label={inbox?.name ?? ''} />
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-2 text-muted-foreground text-xs">
          <span className="font-medium text-foreground">{author}</span>
          {hit.kind === 'note' && <Badge variant="secondary">{t('search.message.note')}</Badge>}
          <span className="ml-auto shrink-0">{when}</span>
        </span>
        <span className="mt-0.5 line-clamp-2 block text-sm">
          <Highlighted snippet={hit.snippet} />
        </span>
        {hit.attachmentName && (
          <span className="mt-0.5 flex items-center gap-1 text-muted-foreground text-xs">
            <FileIcon aria-hidden className="size-3" />
            {t('search.message.file', { name: hit.attachmentName })}
          </span>
        )}
        <span className="mt-0.5 block truncate text-muted-foreground text-xs">
          {t('search.message.in', {
            number: hit.conversationNumber,
            contact: hit.contactName || t('search.conversation.noName'),
          })}
        </span>
      </span>
    </Link>
  );
}

/** A conversation that matched: its number, contact, inbox and state. */
export function ConversationRow({
  hit,
  inbox,
  status,
  when,
}: {
  hit: ConversationHit;
  inbox: InboxLabel | undefined;
  status: string;
  when: string;
}) {
  const { t } = useTranslation();
  return (
    <Link to="/c/$conversationId" params={{ conversationId: hit.id }} className={row} data-result>
      <ChannelIcon provider={inbox?.provider} label={inbox?.name ?? ''} />
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-2 text-sm">
          <span className="font-medium">{t('search.conversation.number', { number: hit.number })}</span>
          <span className="truncate">{hit.contactName || t('search.conversation.noName')}</span>
          <span className="ml-auto shrink-0 text-muted-foreground text-xs">{when}</span>
        </span>
        <span className="mt-0.5 flex items-center gap-2 text-muted-foreground text-xs">
          <span className="truncate">{inbox?.name}</span>
          <Badge variant="outline">{status}</Badge>
        </span>
      </span>
    </Link>
  );
}

/** A contact that matched: name, email, phone and how many conversations the person can see. */
export function ContactRow({ hit }: { hit: ContactHit }) {
  const { t } = useTranslation();
  return (
    <Link to="/contacts/$contactId" params={{ contactId: hit.id }} className={row} data-result>
      <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-muted text-muted-foreground">
        <UserIcon aria-hidden className="size-3.5" />
      </span>
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-2 text-sm">
          <span className="truncate font-medium">{hit.name || t('search.contact.noName')}</span>
          {hit.blocked && <Badge variant="destructive">{t('search.contact.blocked')}</Badge>}
          <span className="ml-auto shrink-0 text-muted-foreground text-xs">
            {t('search.contact.conversations', { count: hit.conversations })}
          </span>
        </span>
        <span className="mt-0.5 block truncate text-muted-foreground text-xs">
          {[hit.email, hit.phone].filter(Boolean).join(' · ')}
        </span>
      </span>
    </Link>
  );
}
