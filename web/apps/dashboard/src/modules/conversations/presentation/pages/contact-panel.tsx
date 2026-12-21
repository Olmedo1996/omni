import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { useQueryClient } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { MailIcon, PhoneIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { AttributesSection } from '@/modules/attributes';
import { CONTACTS_KEY, contactDisplayName, useContact } from '@/modules/contacts';
import { ConversationMacros } from '@/modules/replies';

import { type Conversation, PRIORITIES, type Priority } from '../../domain/conversation';
import { TagsEditor } from '../components/tags-editor';
import { useSetPriority, useSetTags, useSetTeam } from '../hooks/mutations';
import { CONVERSATIONS_KEY, useTagSuggestions } from '../hooks/queries';
import { useDateText } from '../view-models/dates';
import { errorMessage } from '../view-models/messages';
import { TeamSelect } from './team-select';

/**
 * The right column of the open conversation (spec 0015 §9, specs 0018 and 0019): the contact, the
 * actions on the conversation (team, priority, tags) and its information (number, start, first reply).
 */
export function ContactPanel({ conversation, onResolved }: { conversation: Conversation; onResolved?: () => void }) {
  return (
    <div className="flex flex-col divide-y">
      <ContactSection contactId={conversation.contactId} />
      <ActionsSection c={conversation} />
      <ConversationAttributes c={conversation} />
      <ConversationMacros key={conversation.id} conversationId={conversation.id} onResolved={onResolved} />
      <InformationSection c={conversation} />
    </div>
  );
}

/** The conversation's custom attributes (spec 0038 §9), under the actions. */
function ConversationAttributes({ c }: { c: Conversation }) {
  const qc = useQueryClient();
  return (
    <AttributesSection
      model="conversation"
      id={c.id}
      values={c.customAttributes}
      onSaved={() => void qc.invalidateQueries({ queryKey: [...CONVERSATIONS_KEY, 'detail', c.id] })}
    />
  );
}

function ContactSection({ contactId }: { contactId: string }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const q = useContact(contactId);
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
          onSaved={() => void qc.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'detail', c.id] })}
        />
      </div>
    </section>
  );
}

function ActionsSection({ c }: { c: Conversation }) {
  const { t } = useTranslation();
  const setPriority = useSetPriority(c.id);
  const setTags = useSetTags(c.id);
  const setTeam = useSetTeam(c.id);
  const suggestions = useTagSuggestions().data ?? [];
  const error = setTeam.error ?? setPriority.error ?? setTags.error;
  return (
    <section aria-label={t('conversations.panel.actions')} className="flex flex-col gap-3 p-4 text-sm">
      <h3 className="text-sm font-semibold">{t('conversations.panel.actions')}</h3>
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
    </section>
  );
}

function InformationSection({ c }: { c: Conversation }) {
  const { t } = useTranslation();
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
    <section aria-label={t('conversations.panel.information')} className="flex flex-col gap-2 p-4 text-sm">
      <h3 className="text-sm font-semibold">{t('conversations.panel.information')}</h3>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="text-muted-foreground">{k}</dt>
            <dd className="min-w-0 break-words">{v}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
