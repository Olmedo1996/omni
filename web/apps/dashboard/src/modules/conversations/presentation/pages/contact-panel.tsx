import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { MailIcon, PhoneIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { ConversationCopilot } from '@/modules/ai';
import { AttributesSection } from '@/modules/attributes';
import { OrdersSection } from '@/modules/catalog';
import { CONTACTS_KEY, contactDisplayName, MemoriesSection, useContact } from '@/modules/contacts';
import { ConversationCsat } from '@/modules/csat';
import { DealsSection } from '@/modules/deals';
import { useCurrentUser } from '@/modules/identity';
import { ConversationReminders } from '@/modules/reminders';
import { ConversationMacros } from '@/modules/replies';
import { usePanelSection } from '@/shared/preferences/panel-sections';

import { type Conversation, PRIORITIES, type Priority } from '../../domain/conversation';
import { PanelSection } from '../components/panel-section';
import { TagsEditor } from '../components/tags-editor';
import { offerToComposer } from '../hooks/composer-offer';
import { useMentionables } from '../hooks/mentionables';
import { useSetPriority, useSetTags, useSetTeam } from '../hooks/mutations';
import { CONVERSATIONS_KEY, useContactConversations, useTagSuggestions } from '../hooks/queries';
import { ageText } from '../view-models/age';
import { useDateText } from '../view-models/dates';
import { errorMessage } from '../view-models/messages';
import { TeamSelect } from './team-select';

/**
 * The right column of the open conversation (spec 0015 §9, specs 0018, 0019, 0039 and 0041): the
 * contact, the copilot, the actions on the conversation (team, priority, tags), its attributes,
 * macros, the contact's other conversations and its information. Each section folds, and the panel remembers
 * it for the person on this device.
 */
export function ContactPanel({ conversation, onResolved }: { conversation: Conversation; onResolved?: () => void }) {
  const user = useCurrentUser().data?.id ?? '';
  return (
    <div className="flex flex-col divide-y">
      <ContactSection contactId={conversation.contactId} user={user} />
      <CopilotSection key={conversation.id} c={conversation} user={user} />
      <ActionsSection c={conversation} user={user} />
      <RemindersSection key={`reminders-${conversation.id}`} c={conversation} user={user} />
      <ConversationMemories key={`memories-${conversation.contactId}`} c={conversation} user={user} />
      <ConversationDeals key={`deals-${conversation.id}`} c={conversation} user={user} />
      <ConversationOrders key={`orders-${conversation.id}`} c={conversation} user={user} />
      <ConversationCsat key={`csat-${conversation.id}`} conversationId={conversation.id} />
      <ConversationAttributes c={conversation} user={user} />
      <ConversationMacros key={conversation.id} conversationId={conversation.id} onResolved={onResolved} />
      <PreviousSection c={conversation} user={user} />
      <InformationSection c={conversation} user={user} />
    </div>
  );
}

/** The copilot (spec 0041 §9): «Usar» proposes its answer in the composer of this conversation. */
function CopilotSection({ c, user }: { c: Conversation; user: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = usePanelSection(user, 'copilot');
  return (
    <ConversationCopilot
      conversationId={c.id}
      onUse={(text, sources) => offerToComposer(c.id, text, sources)}
      frame={(body) => (
        <PanelSection title={t('conversations.panel.copilot')} open={open} onOpenChange={setOpen}>
          {body}
        </PanelSection>
      )}
    />
  );
}

/** The reminders of the person about this conversation (spec 0052 §9), under the actions. */
function RemindersSection({ c, user }: { c: Conversation; user: string }) {
  const [open, setOpen] = usePanelSection(user, 'reminders');
  const people = useMentionables(c.inboxId) ?? [];
  return (
    <ConversationReminders
      conversationId={c.id}
      people={people}
      frame={(title, body) => (
        <PanelSection title={title} open={open} onOpenChange={setOpen}>
          {body}
        </PanelSection>
      )}
    />
  );
}

/** What the AI remembers of the contact (spec 0064 §9): the team edits, adds and deletes it here too. */
function ConversationMemories({ c, user }: { c: Conversation; user: string }) {
  const [open, setOpen] = usePanelSection(user, 'memories');
  const contact = useContact(c.contactId).data;
  return (
    <MemoriesSection
      contactId={c.contactId}
      canChange={contact ? !contact.deleted : false}
      frame={(title, count, body) => (
        <PanelSection
          title={title}
          open={open}
          onOpenChange={setOpen}
          aside={
            count === null ? null : (
              <span className="text-xs font-normal tabular-nums text-muted-foreground">{count}</span>
            )
          }
        >
          {body}
        </PanelSection>
      )}
    />
  );
}

/**
 * The deals of this conversation (spec 0060 §4): «Nueva oportunidad» creates one for its contact,
 * linked to it.
 */
function ConversationDeals({ c, user }: { c: Conversation; user: string }) {
  const [open, setOpen] = usePanelSection(user, 'deals');
  const contact = useContact(c.contactId).data;
  return (
    <DealsSection
      contactId={c.contactId}
      contactName={contact ? contactDisplayName(contact) : ''}
      conversationId={c.id}
      frame={(title, count, body) => (
        <PanelSection
          title={title}
          open={open}
          onOpenChange={setOpen}
          aside={
            count === null ? null : (
              <span className="text-xs font-normal tabular-nums text-muted-foreground">{count}</span>
            )
          }
        >
          {body}
        </PanelSection>
      )}
    />
  );
}

/** The orders of this conversation (spec 0067 §9): «Nuevo pedido», also with Alt+P. */
function ConversationOrders({ c, user }: { c: Conversation; user: string }) {
  const [open, setOpen] = usePanelSection(user, 'orders');
  return (
    <OrdersSection
      conversationId={c.id}
      frame={(title, count, body) => (
        <PanelSection
          title={title}
          open={open}
          onOpenChange={setOpen}
          aside={
            count === null ? null : (
              <span className="text-xs font-normal tabular-nums text-muted-foreground">{count}</span>
            )
          }
        >
          {body}
        </PanelSection>
      )}
    />
  );
}

/** The conversation's custom attributes (spec 0038 §9), under the actions. */
function ConversationAttributes({ c, user }: { c: Conversation; user: string }) {
  const qc = useQueryClient();
  const [open, setOpen] = usePanelSection(user, 'conversationAttributes');
  return (
    <AttributesSection
      model="conversation"
      id={c.id}
      values={c.customAttributes}
      open={open}
      onOpenChange={setOpen}
      onSaved={() => void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'detail', c.id] })}
    />
  );
}

/**
 * The contact's other conversations (spec 0039 §9): from the inboxes the person sees, newest
 * activity first, each a link that opens it.
 */
function PreviousSection({ c, user }: { c: Conversation; user: string }) {
  const { t, i18n } = useTranslation();
  const [open, setOpen] = usePanelSection(user, 'previous');
  const q = useContactConversations(c.contactId);
  const others = (q.data ?? []).filter((x) => x.id !== c.id);
  return (
    <PanelSection
      title={t('conversations.panel.previous')}
      open={open}
      onOpenChange={setOpen}
      aside={
        q.data ? <span className="text-xs font-normal tabular-nums text-muted-foreground">{others.length}</span> : null
      }
    >
      {q.isPending ? (
        <div className="flex flex-col gap-2" aria-busy="true">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : q.isError ? (
        <div className="flex flex-col items-start gap-2">
          <p className="text-muted-foreground">{t('conversations.panel.previousError')}</p>
          <Button type="button" size="sm" variant="outline" onClick={() => void q.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : others.length === 0 ? (
        <p className="text-muted-foreground">{t('conversations.panel.previousNone')}</p>
      ) : (
        <ul className="-mx-2 flex flex-col">
          {others.map((x) => (
            <li key={x.id}>
              <Link
                to="/c/$conversationId"
                params={{ conversationId: x.id }}
                className="flex flex-col gap-0.5 rounded-md px-2 py-1.5 hover:bg-muted"
              >
                <span className="flex items-center gap-2 text-xs">
                  <span className="font-medium tabular-nums">#{x.number}</span>
                  <Badge variant={x.status === 'resolved' ? 'outline' : 'secondary'}>
                    {t(`conversations.status.${x.status}`)}
                  </Badge>
                  <time dateTime={x.lastActivityAt.toISOString()} className="ml-auto text-muted-foreground">
                    {ageText(x.lastActivityAt, new Date(), i18n.language)}
                  </time>
                </span>
                <span className="truncate text-xs text-muted-foreground">
                  {x.subject || x.lastMessagePreview || t('conversations.row.noMessages')}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </PanelSection>
  );
}

function ContactSection({ contactId, user }: { contactId: string; user: string }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const q = useContact(contactId);
  const [attributes, setAttributes] = usePanelSection(user, 'contactAttributes');
  if (q.isPending) {
    return (
      <div className="flex flex-col gap-3 p-4" aria-busy="true">
        <Skeleton className="h-5 w-32" />
        <Skeleton className="h-4 w-40" />
      </div>
    );
  }
  if (q.isError) return <p className="p-4 text-sm text-muted-foreground">{t('conversations.contact.error')}</p>;
  const c = q.data;
  return (
    <section aria-label={t('conversations.contact.title')} className="flex flex-col gap-3 p-4 text-sm">
      <h2 className="text-base font-semibold">{contactDisplayName(c) || t('conversations.row.unknownContact')}</h2>
      {c.email ? (
        <p className="flex items-center gap-2 text-muted-foreground">
          <MailIcon className="size-4" aria-hidden="true" />
          {c.email}
        </p>
      ) : null}
      {c.phone ? (
        <p className="flex items-center gap-2 text-muted-foreground">
          <PhoneIcon className="size-4" aria-hidden="true" />
          {c.phone}
        </p>
      ) : null}
      {c.blocked ? <p className="text-destructive">{t('conversations.contact.blocked')}</p> : null}
      <Link
        to="/contacts/$contactId"
        params={{ contactId: c.id }}
        className="text-primary underline-offset-4 hover:underline"
      >
        {t('conversations.contact.open')}
      </Link>
      {/* The contact's custom attributes (spec 0038 §9), edited here too. */}
      <div className="-mx-4 -mb-4">
        <AttributesSection
          model="contact"
          id={c.id}
          values={c.customAttributes}
          open={attributes}
          onOpenChange={setAttributes}
          onSaved={() => void qc.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'detail', c.id] })}
        />
      </div>
    </section>
  );
}

function ActionsSection({ c, user }: { c: Conversation; user: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = usePanelSection(user, 'actions');
  const setPriority = useSetPriority(c.id);
  const setTags = useSetTags(c.id);
  const setTeam = useSetTeam(c.id);
  const suggestions = useTagSuggestions().data ?? [];
  const error = setTeam.error ?? setPriority.error ?? setTags.error;
  return (
    <PanelSection title={t('conversations.panel.actions')} open={open} onOpenChange={setOpen}>
      <TeamSelect
        c={c}
        busy={setTeam.isPending}
        onChange={(teamId) => setTeam.mutate({ teamId, version: c.version })}
      />
      <SelectField
        id={`priority-${c.id}`}
        label={t('conversations.panel.priority')}
        value={c.priority}
        disabled={setPriority.isPending}
        onValueChange={(v) => setPriority.mutate({ priority: v as Priority, version: c.version })}
        options={PRIORITIES.map((p) => ({ value: p, label: t(`conversations.priority.${p}`) }))}
      />
      <div className="flex flex-col gap-1">
        <span className="text-sm font-medium">{t('conversations.panel.tags')}</span>
        <TagsEditor
          tags={c.tags}
          suggestions={suggestions.map((s) => s.tag)}
          disabled={setTags.isPending}
          onChange={(tags) => setTags.mutate(tags)}
        />
      </div>
      {error ? <FormError message={errorMessage(t, error)} /> : null}
    </PanelSection>
  );
}

function InformationSection({ c, user }: { c: Conversation; user: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = usePanelSection(user, 'information');
  const date = useDateText();
  const rows: [string, string][] = [
    [t('conversations.panel.reference'), `#${c.number}`],
    [t('conversations.panel.status'), t(`conversations.status.${c.status}`)],
    [t('conversations.panel.started'), c.createdAt ? date(c.createdAt) : '—'],
    [t('conversations.panel.firstReply'), c.firstReplyAt ? date(c.firstReplyAt) : t('conversations.panel.noReplyYet')],
  ];
  // Where a web chat visitor wrote from (spec 0028), shown as text: the site reported it.
  if (c.visitor?.pageUrl) rows.push([t('webchat.inbox.page'), c.visitor.pageUrl]);
  if (c.visitor?.browser) rows.push([t('webchat.inbox.browser'), c.visitor.browser]);
  return (
    <PanelSection title={t('conversations.panel.information')} open={open} onOpenChange={setOpen}>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="text-muted-foreground">{k}</dt>
            <dd className="min-w-0 break-words">{v}</dd>
          </div>
        ))}
      </dl>
    </PanelSection>
  );
}
