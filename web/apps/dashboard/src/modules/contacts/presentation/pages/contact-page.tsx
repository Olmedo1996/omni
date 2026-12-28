import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SectionCard } from '@omni/ui/components/section-card';
import { useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate, useParams, useSearch } from '@tanstack/react-router';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { AttributesSection } from '@/modules/attributes';
import { ConsentSection } from '@/modules/campaigns';
import { OrdersSection } from '@/modules/catalog';
import { ContactConversationsSection } from '@/modules/conversations';
import { DealsSection } from '@/modules/deals';
import { useCurrentUser } from '@/modules/identity';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { type ContactFields, displayName } from '../../domain/contact';
import { otherOf } from '../../domain/duplicate';
import { DuplicateContactError, VersionConflictError } from '../../domain/errors';
import { ContactActions } from '../components/contact-actions';
import { ContactForm } from '../components/contact-form';
import { HistoryPanel } from '../components/history-panel';
import { MergePanel } from '../components/merge-panel';
import { NotesPanel } from '../components/notes-panel';
import { useContactDuplicates, useDismissDuplicate } from '../hooks/duplicate-queries';
import { useMerges } from '../hooks/merge-queries';
import { useContactAction, useMergeActions, useNoteActions, useUpdateContact } from '../hooks/mutations';
import { useContactPermissions } from '../hooks/permissions';
import { CONTACTS_KEY, useContact, useHistory, useNotes } from '../hooks/queries';
import { useContactMerge } from '../hooks/use-contact-merge';
import { MemoriesSection } from '../lazy-parts';
import { useDateText } from '../view-models/dates';
import { errorMessage, fieldErrors } from '../view-models/messages';

// The merge texts (spec 0037) load with this page.
loadLazyTexts();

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
  const { mergedFrom, mergeWith } = useSearch({ strict: false }) as { mergedFrom?: string; mergeWith?: string };
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const dateText = useDateText();
  useDocumentTitle('contacts.list.title');
  const can = useContactPermissions();
  const me = useCurrentUser().data?.id;
  const contact = useContact(contactId);
  const update = useUpdateContact(contactId);
  const actions = useContactAction(contactId);
  const noteActions = useNoteActions(contactId);
  const history = useHistory(contactId);
  const erased = contact.data?.erased ?? false;
  const notes = useNotes(contactId, contact.data !== undefined && !erased);
  const [saved, setSaved] = useState(false);
  const canMerge = can('merge');
  const live = contact.data !== undefined && !contact.data.deleted && !erased;
  const merges = useMerges(contactId, canMerge && live);
  const mergeFlow = useContactMerge(contactId);
  const { undo } = useMergeActions();
  const from = useContact(mergedFrom ?? '', mergedFrom !== undefined);
  // Spec 0065: the possible duplicates of this contact, and the pair opened from their list.
  const duplicates = useContactDuplicates(contactId, canMerge && live);
  const dismiss = useDismissDuplicate();
  const opened = useRef<string | null>(null);
  useEffect(() => {
    if (!mergeWith || !canMerge || !live || opened.current === mergeWith) return;
    opened.current = mergeWith;
    mergeFlow.start(mergeWith);
  }, [mergeWith, canMerge, live, mergeFlow]);
  const mergedInto = contact.data?.mergedIntoId ?? null;

  // A merged contact leads to the one that stayed (spec 0037 §9).
  useEffect(() => {
    if (mergedInto)
      void navigate({
        to: '/contacts/$contactId',
        params: { contactId: mergedInto },
        search: { mergedFrom: contactId },
        replace: true,
      });
  }, [mergedInto, contactId, navigate]);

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
  if (!contact.data || mergedInto) {
    return (
      <PageContainer>
        <p role="status">{t('contacts.detail.loading')}</p>
      </PageContainer>
    );
  }
  const c = contact.data;
  const editable = can('write') && !c.deleted && !c.erased;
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
      {from.data?.mergedIntoId === c.id && from.data.mergedAt ? (
        <p role="status">
          {t('contactMerge.fromMerged', {
            name: displayName(from.data) || t('contactMerge.unnamed'),
            date: dateText(from.data.mergedAt),
          })}
        </p>
      ) : null}
      {undo.data ? (
        <div role="status" className="text-sm">
          <p>{t('contactMerge.undone', { name: displayName(undo.data.restored) || t('contactMerge.unnamed') })}</p>
          {undo.data.clearedFields.length > 0 ? (
            <p>
              {t('contactMerge.cleared', {
                fields: undo.data.clearedFields
                  .map((f) => (f === 'name' || f === 'email' || f === 'phone' ? t(`contactMerge.fields.${f}`) : f))
                  .join(', '),
              })}
            </p>
          ) : null}
        </div>
      ) : null}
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
        canBlock={can('block')}
        canDelete={can('delete')}
        canErase={can('erase')}
        pending={busy}
        onBlock={(reason) => actions.block.mutate(reason)}
        onUnblock={() => actions.unblock.mutate()}
        onDelete={() => actions.remove.mutate()}
        onRestore={() => actions.restore.mutate()}
        onErase={() => actions.erase.mutate(undefined, { onSuccess: () => void navigate({ to: '/contacts' }) })}
      />
      {canMerge && live && (duplicates.data?.length ?? 0) > 0 ? (
        <div role="status" className="flex flex-col gap-2 rounded-lg border p-3 text-sm">
          {duplicates.data?.map((d) => {
            const other = otherOf(d, c.id);
            return (
              <div key={d.id} className="flex flex-wrap items-center gap-2">
                <span className="flex-1">
                  {t(`contactMerge.duplicates.notice.${d.reason}`, {
                    name: displayName(other) || t('contactMerge.unnamed'),
                    value: d.value,
                  })}
                </span>
                <Button type="button" size="sm" onClick={() => mergeFlow.start(other.id)}>
                  {t('contactMerge.duplicates.review')}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={dismiss.isPending}
                  onClick={() => dismiss.mutate(d.id)}
                >
                  {t('contactMerge.duplicates.dismiss')}
                </Button>
              </div>
            );
          })}
        </div>
      ) : null}
      {canMerge && live ? (
        <div>
          <Button type="button" variant="outline" onClick={() => mergeFlow.start()}>
            {t('contactMerge.open')}
          </Button>
          <MergePanel {...mergeFlow.panel} />
        </div>
      ) : null}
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
              ) : update.error instanceof DuplicateContactError && update.error.contactId && canMerge ? (
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => {
                    const other = update.error instanceof DuplicateContactError ? update.error.contactId : null;
                    update.reset();
                    if (other) mergeFlow.start(other);
                  }}
                >
                  {t('contactMerge.duplicate')}
                </Button>
              ) : null
            }
          />
        </SectionCard>
      ) : null}

      {!c.erased ? (
        <div className="rounded-xl border">
          <AttributesSection
            model="contact"
            id={c.id}
            values={c.customAttributes}
            canEdit={editable}
            onSaved={() => void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'detail', c.id] })}
          />
        </div>
      ) : null}

      {!c.erased ? (
        <ConsentSection
          contactId={c.id}
          consent={c.marketingConsent}
          canEdit={editable}
          onChanged={() => void queryClient.invalidateQueries({ queryKey: [...CONTACTS_KEY, 'detail', c.id] })}
        />
      ) : null}

      {!c.erased ? (
        <ContactConversationsSection
          contactId={c.id}
          frame={(title, _count, body) => <SectionCard title={title}>{body}</SectionCard>}
        />
      ) : null}

      {!c.erased ? (
        <DealsSection
          contactId={c.id}
          contactName={displayName(c)}
          frame={(title, _count, body) => <SectionCard title={title}>{body}</SectionCard>}
        />
      ) : null}

      {!c.erased ? (
        <OrdersSection
          contactId={c.id}
          frame={(title, _count, body) => <SectionCard title={title}>{body}</SectionCard>}
        />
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
        <MemoriesSection
          contactId={c.id}
          canChange={editable}
          frame={(title, _count, body) => <SectionCard title={title}>{body}</SectionCard>}
        />
      ) : null}

      {!c.erased ? (
        <SectionCard title={t('contacts.detail.notes')}>
          <p className="text-muted-foreground text-sm">{t('contacts.detail.notesHint')}</p>
          <NotesPanel
            notes={notes.data?.pages.flatMap((p) => p.items) ?? []}
            myUserId={me}
            canAdd={editable}
            canEdit={editable}
            canDeleteAny={can('delete')}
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
          undoable={merges.data?.map((m) => m.id) ?? []}
          undoPending={undo.isPending}
          onUndo={(mergeId) => undo.mutate({ keptId: contactId, mergeId })}
        />
        <FormError message={translate(undo.error ? errorMessage(undo.error) : undefined)} />
      </SectionCard>
    </PageContainer>
  );
}
