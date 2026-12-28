import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { Label } from '@omni/ui/components/label';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SelectField } from '@omni/ui/components/select-field';
import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Choices, type ListAddress, ListFilterBar, ListViews } from '@/modules/attributes';
import { useInboxes } from '@/modules/inboxes';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import type { ContactSort } from '../../domain/contact';
import { InvalidCursorError } from '../../domain/errors';
import { ContactForm } from '../components/contact-form';
import { ContactTable } from '../components/contact-table';
import { useCreateContact } from '../hooks/mutations';
import { useContactPermissions } from '../hooks/permissions';
import { useContactList } from '../hooks/queries';
import { duplicateOf, errorMessage, fieldErrors } from '../view-models/messages';

const SORTS: readonly ContactSort[] = ['name', 'recent'];
const SEARCH_DELAY_MS = 300;

/** Waits for the person to stop typing before the value is used. */
function useDebounced(value: string, ms: number): string {
  const [debounced, setDebounced] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setDebounced(value), ms);
    return () => clearTimeout(timer);
  }, [value, ms]);
  return debounced;
}

/** Pressing `/` outside a field jumps to the search (spec 0007 §8). */
function useSlashFocus(ref: React.RefObject<HTMLInputElement | null>) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const typing = target && (target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(target.tagName));
      if (e.key === '/' && !typing && !e.metaKey && !e.ctrlKey && !e.altKey) {
        e.preventDefault();
        ref.current?.focus();
      }
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [ref]);
}

/** /contacts (spec 0007 §8): search, sort, filters and the pages of the list. */
export function ContactsPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const navigate = useNavigate();
  useDocumentTitle('contacts.list.title');
  const can = useContactPermissions();
  const canWrite = can('write');
  const canSeeDeleted = can('delete');

  const searchRef = useRef<HTMLInputElement>(null);
  useSlashFocus(searchRef);
  const [text, setText] = useState('');
  const q = useDebounced(text, SEARCH_DELAY_MS);
  const [sort, setSort] = useState<ContactSort>('name');
  const [blocked, setBlocked] = useState(false);
  const [deleted, setDeleted] = useState(false);
  const [creating, setCreating] = useState(false);
  const [needOne, setNeedOne] = useState(false);

  const search = useSearch({ strict: false }) as ListAddress;
  const inboxes = useInboxes(false).data;
  // The channels of the company's inboxes, for the «channel» condition (spec 0038 §4).
  const choices = useMemo<Choices>(() => {
    const providers = [...new Set((inboxes ?? []).map((i) => i.connection.provider))].sort();
    return { channel: providers.map((p) => ({ value: p, label: p })) };
  }, [inboxes]);
  const go = (next: ListAddress) => void navigate({ to: '/contacts', search: next });
  const list = useContactList({ q, sort, blocked, deleted, filter: search.filter });
  const create = useCreateContact();
  const contacts = list.data?.pages.flatMap((p) => p.items) ?? [];
  const searching = q.trim().length >= 2;

  // A cursor that stopped being valid (the secret rotated): go back to the first page.
  useEffect(() => {
    if (list.error instanceof InvalidCursorError) void list.refetch();
  }, [list.error, list.refetch]);

  const submit = async (f: { name: string; email: string; phone: string }) => {
    if (!f.name.trim() && !f.email.trim() && !f.phone.trim()) {
      setNeedOne(true);
      return;
    }
    setNeedOne(false);
    try {
      const saved = await create.mutateAsync(f);
      void navigate({ to: '/contacts/$contactId', params: { contactId: saved.id } });
    } catch {
      // The error is shown by the form, from create.error.
    }
  };
  const existing = duplicateOf(create.error);

  return (
    <PageContainer>
      <PageHeader title={t('contacts.list.title')} description={t('contacts.list.description')} />
      {can('merge') ? (
        <div>
          <Link to="/contacts/duplicates" className="text-sm underline-offset-4 hover:underline">
            {t('contacts.list.duplicates')}
          </Link>
        </div>
      ) : null}
      {canWrite ? (
        <div>
          {creating ? (
            <section aria-label={t('contacts.create.title')} className="flex flex-col gap-3 rounded-lg border p-4">
              <h2 className="font-medium">{t('contacts.create.title')}</h2>
              <p className="text-muted-foreground text-sm">{t('contacts.create.hint')}</p>
              <ContactForm
                idPrefix="new-contact"
                label={t('contacts.create.title')}
                initial={{ name: '', email: '', phone: '' }}
                canEdit
                pending={create.isPending}
                submitLabel={t('contacts.create.submit')}
                pendingLabel={t('contacts.create.submitting')}
                error={
                  needOne ? { key: 'contacts.create.needOne' } : create.error ? errorMessage(create.error) : undefined
                }
                fieldErrors={fieldErrors(create.error)}
                onSubmit={(f) => void submit(f)}
                errorActions={
                  existing ? (
                    <Link
                      to="/contacts/$contactId"
                      params={{ contactId: existing }}
                      className="text-sm underline underline-offset-4"
                    >
                      {t('contacts.create.seeExisting')}
                    </Link>
                  ) : null
                }
                extra={
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => {
                      setCreating(false);
                      setNeedOne(false);
                      create.reset();
                    }}
                  >
                    {t('contacts.create.cancel')}
                  </Button>
                }
              />
            </section>
          ) : (
            <Button type="button" onClick={() => setCreating(true)}>
              {t('contacts.list.new')}
            </Button>
          )}
        </div>
      ) : null}

      <div className="flex flex-wrap items-end gap-4">
        <div className="flex min-w-60 flex-1 flex-col gap-1">
          <Label htmlFor="contact-search">{t('contacts.list.search')}</Label>
          <Input
            id="contact-search"
            ref={searchRef}
            type="search"
            value={text}
            maxLength={100}
            aria-describedby="contact-search-hint"
            onChange={(e) => setText(e.target.value)}
          />
          <p id="contact-search-hint" className="text-muted-foreground text-xs">
            {t('contacts.list.searchHint')}
          </p>
        </div>
        <SelectField
          id="contact-sort"
          label={t('contacts.list.sort')}
          value={sort}
          onValueChange={(v) => setSort(v === 'recent' ? 'recent' : 'name')}
          options={SORTS.map((s) => ({ value: s, label: t(`contacts.list.sorts.${s}`) }))}
        />
        <CheckboxField
          id="contact-blocked-only"
          label={t('contacts.list.blockedOnly')}
          checked={blocked}
          onCheckedChange={setBlocked}
        />
      </div>

      <ListViews type="contact" active={search.view ?? null} onOpen={go} />
      <ListFilterBar type="contact" address={search} choices={choices} onChange={go} />

      {canSeeDeleted ? (
        <fieldset className="flex gap-2 border-0 p-0">
          <legend className="sr-only">{t('contacts.list.tabs')}</legend>
          <Button
            type="button"
            size="sm"
            variant={deleted ? 'outline' : 'default'}
            aria-pressed={!deleted}
            onClick={() => setDeleted(false)}
          >
            {t('contacts.list.active')}
          </Button>
          <Button
            type="button"
            size="sm"
            variant={deleted ? 'default' : 'outline'}
            aria-pressed={deleted}
            onClick={() => setDeleted(true)}
          >
            {t('contacts.list.deleted')}
          </Button>
        </fieldset>
      ) : null}

      {list.data ? (
        contacts.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>
                {searching || blocked || search.filter
                  ? t('contacts.list.emptySearch')
                  : deleted
                    ? t('contacts.list.emptyDeleted')
                    : t('contacts.list.empty')}
              </EmptyTitle>
              {!searching && !blocked && !deleted && !search.filter ? (
                <EmptyDescription>{t('contacts.list.emptyHint')}</EmptyDescription>
              ) : null}
            </EmptyHeader>
          </Empty>
        ) : (
          <>
            <ContactTable contacts={contacts} />
            {list.hasNextPage ? (
              <div>
                <Button
                  type="button"
                  variant="outline"
                  disabled={list.isFetchingNextPage}
                  onClick={() => void list.fetchNextPage()}
                >
                  {list.isFetchingNextPage ? t('contacts.list.loadingMore') : t('contacts.list.loadMore')}
                </Button>
              </div>
            ) : null}
          </>
        )
      ) : list.isError ? (
        <FormError message={translate(errorMessage(list.error))} />
      ) : (
        <p role="status">{t('common.loading')}</p>
      )}
      {list.data && list.isError ? <FormError message={translate(errorMessage(list.error))} /> : null}
    </PageContainer>
  );
}
