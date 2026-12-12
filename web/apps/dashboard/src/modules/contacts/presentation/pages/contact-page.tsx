import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SectionCard } from '@omni/ui/components/section-card';
import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate, useParams } from '@tanstack/react-router';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCurrentUser } from '@/modules/identity';
import { useActiveTenant } from '@/modules/tenancy';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { type ContactFields, can, displayName } from '../../domain/contact';
import { VersionConflictError } from '../../domain/errors';
import { ContactActions } from '../components/contact-actions';
import { ContactForm } from '../components/contact-form';
import { HistoryPanel } from '../components/history-panel';
import { NotesPanel } from '../components/notes-panel';
import { useContactAction, useNoteActions, useUpdateContact } from '../hooks/mutations';
import { CONTACTS_KEY, useContact, useHistory, useNotes } from '../hooks/queries';
import { useDateText } from '../view-models/dates';
import { errorMessage, fieldErrors } from '../view-models/messages';

/** Only what the person changed: absent fields stay as they are on the server. */
function changes(current: ContactFields, next: ContactFields): Partial<ContactFields> {
  const out: Partial<ContactFields> = {};
  for (const key of ['name', 'email', 'phone'] as const) {
    if (next[key].trim() !== current[key]) out[key] = next[key];
  }
  return out;
}

/** /contacts/$contactId (spec 0007 §8): details, channels, notes and history. */
export function ContactPage() {
  const { contactId } = useParams({ strict: false }) as { contactId: string };
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const dateText = useDateText();
  useDocumentTitle('contacts.list.title');
  const role = useActiveTenant().data?.role;
  const me = useCurrentUser().data?.id;
  const contact = useContact(contactId);
  const update = useUpdateContact(contactId);
  const actions = useContactAction(contactId);
  const noteActions = useNoteActions(contactId);
  const history = useHistory(contactId);
  const erased = contact.data?.erased ?? false;
  const notes = useNotes(contactId, contact.data !== undefined && !erased);
  const [saved, setSaved] = useState(false);

  if (contact.isError) {
    return (
      <PageContainer>
        <FormError message={translate(errorMessage(contact.error))} />
        <Button asChild variant="outline">
          <Link to="/contacts">{t('contacts.detail.back')}</Link>
        </Button>
      </PageContainer>
    );
  }
  if (!contact.data) {
    return (
      <PageContainer>
        <p role="status">{t('contacts.detail.loading')}</p>
      </PageContainer>
    );
  }
  const c = contact.data;
  const editable = can(role, 'write') && !c.deleted && !c.erased;
  const current: ContactFields = { name: c.name ?? '', email: c.email ?? '', phone: c.phone ?? '' };
  const actionError = [actions.block, actions.unblock, actions.restore, actions.remove, actions.erase]
    .map((m) => m.error)
    .find(Boolean);
  const busy = [actions.block, actions.unblock, actions.restore, actions.remove, actions.erase].some(
    (m) => m.isPending,
  );
  const noteError = noteActions.add.error ?? noteActions.edit.error ?? noteActions.remove.error;

  const save = (next: ContactFields) => {
    const diff = changes(current, next);
    setSaved(false);
    if (Object.keys(diff).length === 0) return;
    update.mutate({ fields: diff, version: c.version }, { onSuccess: () => setSaved(true) });
  };
  const reload = () => {
    update.reset();
    void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'detail', contactId] });
  };

  return (
    <PageContainer>
      <PageHeader title={displayName(c) || t('contacts.list.unnamed')} />
      <Link to="/contacts" className="text-sm underline-offset-4 hover:underline">
        {t('contacts.detail.back')}
      </Link>
      {c.erased ? <p role="status">{t('contacts.detail.erasedNotice')}</p> : null}
      {c.deleted && !c.erased ? <p role="status">{t('contacts.detail.deletedNotice')}</p> : null}
      {c.blocked ? (
        <div role="status" className="rounded-lg border border-destructive/40 p-3 text-sm">
          <p className="font-medium">{t('contacts.detail.blockedNotice')}</p>
          {c.blockedBy && c.blockedAt ? (
            <p>{t('contacts.detail.blockedBy', { name: c.blockedBy.displayName, date: dateText(c.blockedAt) })}</p>
          ) : null}
          {c.blockReason ? <p>{t('contacts.detail.blockReason', { reason: c.blockReason })}</p> : null}
        </div>
      ) : null}

      <ContactActions
        blocked={c.blocked}
        deleted={c.deleted}
        erased={c.erased}
        canBlock={can(role, 'block')}
        canDelete={can(role, 'delete')}
        canErase={can(role, 'erase')}
        pending={busy}
        onBlock={(reason) => actions.block.mutate(reason)}
        onUnblock={() => actions.unblock.mutate()}
        onDelete={() => actions.remove.mutate()}
        onRestore={() => actions.restore.mutate()}
        onErase={() => actions.erase.mutate(undefined, { onSuccess: () => void navigate({ to: '/contacts' }) })}
      />
      <FormError message={translate(actionError ? errorMessage(actionError) : undefined)} />

      {!c.erased ? (
        <SectionCard title={t('contacts.detail.data')}>
          <ContactForm
            // A new version (saved here or reloaded) shows its values in the uncontrolled inputs.
            key={c.version}
            idPrefix="contact"
            label={t('contacts.detail.data')}
            initial={current}
            canEdit={editable}
            pending={update.isPending}
            saved={saved}
            submitLabel={t('contacts.detail.save')}
            pendingLabel={t('contacts.detail.saving')}
            error={update.error ? errorMessage(update.error) : undefined}
            fieldErrors={fieldErrors(update.error)}
            onSubmit={save}
            errorActions={
              update.error instanceof VersionConflictError ? (
                <Button type="button" variant="outline" onClick={reload}>
                  {t('contacts.detail.reload')}
                </Button>
              ) : null
            }
          />
        </SectionCard>
      ) : null}

      {!c.erased ? (
        <SectionCard title={t('contacts.detail.identities')}>
          <p className="text-muted-foreground text-sm">{t('contacts.detail.identitiesHint')}</p>
          {c.identities.length === 0 ? (
            <p className="text-muted-foreground">{t('contacts.detail.noIdentities')}</p>
          ) : (
            <ul className="flex flex-col gap-1">
              {c.identities.map((i) => (
                <li key={i.id}>
                  {t('contacts.detail.identityOf', { provider: i.provider, label: i.label || i.externalId })}
                </li>
              ))}
            </ul>
          )}
        </SectionCard>
      ) : null}

      {!c.erased ? (
        <SectionCard title={t('contacts.detail.notes')}>
          <p className="text-muted-foreground text-sm">{t('contacts.detail.notesHint')}</p>
          <NotesPanel
            notes={notes.data?.pages.flatMap((p) => p.items) ?? []}
            myUserId={me}
            canAdd={editable}
            canEdit={editable}
            canDeleteAny={can(role, 'delete')}
            hasMore={notes.hasNextPage}
            loadingMore={notes.isFetchingNextPage}
            pending={noteActions.add.isPending || noteActions.edit.isPending || noteActions.remove.isPending}
            error={noteError ? errorMessage(noteError) : undefined}
            onAdd={(body) => noteActions.add.mutateAsync(body)}
            onEdit={(noteId, body) => noteActions.edit.mutateAsync({ noteId, body })}
            onDelete={(noteId) => noteActions.remove.mutate(noteId)}
            onLoadMore={() => void notes.fetchNextPage()}
          />
        </SectionCard>
      ) : null}

      <SectionCard title={t('contacts.detail.history')}>
        <p className="text-muted-foreground text-sm">{t('contacts.detail.historyHint')}</p>
        <HistoryPanel
          entries={history.data?.pages.flatMap((p) => p.items) ?? []}
          hasMore={history.hasNextPage}
          loadingMore={history.isFetchingNextPage}
          onLoadMore={() => void history.fetchNextPage()}
        />
      </SectionCard>
    </PageContainer>
  );
}
