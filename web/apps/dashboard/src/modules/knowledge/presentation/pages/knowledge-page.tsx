import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Link } from '@tanstack/react-router';
import {
  EyeIcon,
  EyeOffIcon,
  FileUpIcon,
  PencilIcon,
  PlusIcon,
  RefreshCwIcon,
  SearchIcon,
  Trash2Icon,
} from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCan } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { embeddedShare, isLive, KINDS, type Kind, type Source, type WrittenFields } from '../../domain/knowledge';
import { PageForm } from '../components/page-form';
import { type PdfFields, PdfForm } from '../components/pdf-form';
import { WrittenForm } from '../components/written-form';
import {
  useAddPage,
  usePublish,
  useRefreshPage,
  useRemoveSource,
  useSavePdf,
  useSaveWritten,
} from '../hooks/mutations';
import { useCategories, useKnowledgeSearch, useSource, useSources } from '../hooks/queries';
import { useDateText } from '../view-models/dates';
import { errorMessage, serverFieldErrors } from '../view-models/messages';
import { HelpPlacement } from './help-placement';

loadLazyTexts();

type Editing =
  | { kind: 'article' | 'faq'; source: Source | null }
  | { kind: 'page' }
  | { kind: 'pdf'; source: Source | null }
  | null;

/** /settings/knowledge (spec 0041 §9, §18): the company's articles, FAQs, web pages and PDFs, and a search to try them. */
export function KnowledgePage() {
  const { t } = useTranslation();
  const when = useDateText();
  const translate = useTranslateMessage();
  useDocumentTitle('knowledge.title');
  const canManage = useCan('knowledge.manage');
  // Turning on search by meaning is an AI setting: administrators only.
  const isAdmin = useCan('ai.manage');
  const manage = canManage;
  const [tab, setTab] = useState<Kind>('article');
  const [query, setQuery] = useState('');
  const [editing, setEditing] = useState<Editing>(null);
  const [notice, setNotice] = useState('');
  const [categoryId, setCategoryId] = useState('');
  const categories = useCategories();
  const writtenTab = tab === 'article' || tab === 'faq';
  const list = useSources({ kind: tab, query, ...(writtenTab && categoryId ? { categoryId } : {}) });
  const save = useSaveWritten();
  const addPage = useAddPage();
  const savePdf = useSavePdf();
  const publish = usePublish();
  const remove = useRemoveSource();
  const refresh = useRefreshPage();
  const written = editing?.kind === 'article' || editing?.kind === 'faq' ? editing : null;
  const editingId = written?.source?.id ?? null;
  const full = useSource(editingId);
  const rows = list.data?.items ?? [];
  const actionError = publish.error ?? remove.error ?? refresh.error;

  const submitWritten = (fields: WrittenFields) => {
    const current = written?.source ?? null;
    save.mutate(
      { id: current?.id ?? null, version: full.data?.version ?? current?.version ?? 0, fields },
      {
        onSuccess: () => {
          setNotice(current ? t('knowledge.saved') : t('knowledge.created'));
          setEditing(null);
        },
      },
    );
  };

  const submitPdf = (fields: PdfFields) => {
    const current = editing?.kind === 'pdf' ? editing.source : null;
    savePdf.mutate(
      { id: current?.id ?? null, version: current?.version ?? 0, ...fields },
      {
        onSuccess: () => {
          setNotice(current ? t('knowledge.pdf.replaced') : t('knowledge.pdf.uploaded'));
          setEditing(null);
        },
      },
    );
  };

  const open = (e: Editing) => {
    save.reset();
    addPage.reset();
    savePdf.reset();
    setEditing(e);
  };

  const newSource = (): Editing =>
    tab === 'page' ? { kind: 'page' } : tab === 'pdf' ? { kind: 'pdf', source: null } : { kind: tab, source: null };

  return (
    <PageContainer>
      <PageHeader title={t('knowledge.title')} description={t('knowledge.description')} />
      <p className="text-sm">
        <Link to="/settings/knowledge/help-center" className="underline underline-offset-4">
          {t('knowledge.help.link')} →
        </Link>
      </p>
      {list.data ? (
        <p className="text-sm text-muted-foreground">
          {list.data.semantic ? t('knowledge.semanticOn') : t('knowledge.semanticOff')}{' '}
          {!list.data.semantic && isAdmin ? (
            <Link to="/settings/ai" className="underline underline-offset-4">
              {t('knowledge.aiSettingsLink')}
            </Link>
          ) : null}
        </p>
      ) : null}
      {manage ? null : <p className="text-sm text-muted-foreground">{t('knowledge.readOnly')}</p>}
      <div role="tablist" aria-label={t('knowledge.title')} className="flex flex-wrap gap-1 border-b">
        {KINDS.map((k) => (
          <button
            key={k}
            type="button"
            role="tab"
            id={`kb-tab-${k}`}
            aria-selected={tab === k}
            aria-controls="kb-tab-panel"
            onClick={() => setTab(k)}
            className="-mb-px border-transparent border-b-2 px-3 py-2 text-sm aria-selected:border-primary aria-selected:font-medium"
          >
            {t(`knowledge.tabs.${k}`)}
          </button>
        ))}
      </div>
      <div role="tabpanel" id="kb-tab-panel" aria-labelledby={`kb-tab-${tab}`} className="flex flex-col gap-4">
        <div className="flex flex-wrap items-center gap-3">
          <Input
            aria-label={t('knowledge.filter')}
            placeholder={t('knowledge.filter')}
            className="max-w-64"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          {writtenTab && (categories.data?.length ?? 0) > 0 ? (
            <select
              aria-label={t('knowledge.help.filterCategory')}
              className="h-9 rounded-md border bg-background px-2 text-sm"
              value={categoryId}
              onChange={(e) => setCategoryId(e.target.value)}
            >
              <option value="">{t('knowledge.help.allCategories')}</option>
              {categories.data?.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          ) : null}
          {manage ? (
            <Button type="button" className="ml-auto" onClick={() => open(newSource())}>
              <PlusIcon aria-hidden="true" />
              {tab === 'article'
                ? t('knowledge.newArticle')
                : tab === 'faq'
                  ? t('knowledge.newFaq')
                  : tab === 'pdf'
                    ? t('knowledge.uploadPdf')
                    : t('knowledge.addPage')}
            </Button>
          ) : null}
        </div>
        {notice ? <FormStatus>{notice}</FormStatus> : null}
        {actionError ? <p role="alert">{translate(errorMessage(actionError))}</p> : null}
        {list.isPending ? (
          <div className="flex flex-col gap-2" aria-busy="true">
            {[0, 1, 2].map((i) => (
              <Skeleton key={i} className="h-10 w-full" />
            ))}
          </div>
        ) : list.isError ? (
          <div role="alert" className="flex flex-col items-start gap-2 text-sm">
            {t('knowledge.loadError')}
            <Button type="button" size="sm" variant="outline" onClick={() => void list.refetch()}>
              {t('common.retry')}
            </Button>
          </div>
        ) : rows.length === 0 ? (
          <Empty>
            <EmptyHeader>
              <EmptyTitle>{t(`knowledge.empty.${tab}`)}</EmptyTitle>
              <EmptyDescription>{t(`knowledge.emptyHint.${tab}`)}</EmptyDescription>
            </EmptyHeader>
          </Empty>
        ) : (
          <Table>
            <TableCaption className="sr-only">{t(`knowledge.tabs.${tab}`)}</TableCaption>
            <TableHeader>
              <TableRow>
                <TableHead scope="col">
                  {tab === 'faq'
                    ? t('knowledge.table.question')
                    : tab === 'page'
                      ? t('knowledge.table.page')
                      : tab === 'pdf'
                        ? t('knowledge.table.file')
                        : t('knowledge.table.title')}
                </TableHead>
                <TableHead scope="col">{t('knowledge.table.status')}</TableHead>
                <TableHead scope="col">{t('knowledge.table.updated')}</TableHead>
                {manage ? (
                  <TableHead scope="col" className="text-right">
                    {t('knowledge.table.actions')}
                  </TableHead>
                ) : null}
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((s) => (
                <TableRow key={s.id}>
                  <TableCell>
                    <span className="font-medium">{s.title}</span>
                    {s.url ? (
                      <a
                        href={s.url}
                        target="_blank"
                        rel="noreferrer noopener"
                        className="block max-w-96 truncate text-xs text-muted-foreground underline-offset-4 hover:underline"
                      >
                        {s.url}
                      </a>
                    ) : (
                      <span className="block max-w-96 truncate text-xs text-muted-foreground">
                        {s.fileName ?? s.body}
                      </span>
                    )}
                  </TableCell>
                  <TableCell>
                    <Badge variant={s.status === 'failed' ? 'destructive' : isLive(s) ? 'secondary' : 'outline'}>
                      {t(`knowledge.status.${s.status}`)}
                    </Badge>
                    {s.public && s.status === 'published' ? (
                      <Badge variant="outline" className="ml-1">
                        {t('knowledge.help.chip')}
                      </Badge>
                    ) : null}
                    {s.failure ? (
                      <span className="block text-xs text-destructive">{t(`knowledge.failure.${s.failure}`)}</span>
                    ) : null}
                    {isLive(s) && list.data?.semantic ? <EmbeddedLine source={s} /> : null}
                  </TableCell>
                  <TableCell className="text-muted-foreground text-sm">{when(s.updatedAt)}</TableCell>
                  {manage ? (
                    <TableCell className="text-right">
                      <div className="flex justify-end gap-1">
                        {s.kind === 'page' ? (
                          <Button
                            type="button"
                            size="icon"
                            variant="ghost"
                            aria-label={`${t('knowledge.refresh')} ${s.title}`}
                            disabled={refresh.isPending || s.status === 'fetching'}
                            onClick={() =>
                              refresh.mutate(s.id, { onSuccess: () => setNotice(t('knowledge.refreshing')) })
                            }
                          >
                            <RefreshCwIcon aria-hidden="true" />
                          </Button>
                        ) : (
                          <>
                            <Button
                              type="button"
                              size="icon"
                              variant="ghost"
                              aria-label={`${s.status === 'published' ? t('knowledge.unpublish') : t('knowledge.publish')} ${s.title}`}
                              disabled={publish.isPending}
                              onClick={() =>
                                publish.mutate(
                                  { id: s.id, version: s.version, publish: s.status !== 'published' },
                                  {
                                    onSuccess: (n) =>
                                      setNotice(
                                        n.status === 'published'
                                          ? t('knowledge.publishedNotice')
                                          : t('knowledge.unpublishedNotice'),
                                      ),
                                  },
                                )
                              }
                            >
                              {s.status === 'published' ? (
                                <EyeOffIcon aria-hidden="true" />
                              ) : (
                                <EyeIcon aria-hidden="true" />
                              )}
                            </Button>
                            {s.kind === 'pdf' ? (
                              <Button
                                type="button"
                                size="icon"
                                variant="ghost"
                                aria-label={`${t('knowledge.pdf.replaceAction')} ${s.title}`}
                                onClick={() => open({ kind: 'pdf', source: s })}
                              >
                                <FileUpIcon aria-hidden="true" />
                              </Button>
                            ) : (
                              <Button
                                type="button"
                                size="icon"
                                variant="ghost"
                                aria-label={`${t('knowledge.edit')} ${s.title}`}
                                onClick={() => open({ kind: s.kind === 'faq' ? 'faq' : 'article', source: s })}
                              >
                                <PencilIcon aria-hidden="true" />
                              </Button>
                            )}
                          </>
                        )}
                        <ConfirmDialog
                          trigger={
                            <Button
                              type="button"
                              size="icon"
                              variant="ghost"
                              aria-label={`${t('knowledge.delete')} ${s.title}`}
                            >
                              <Trash2Icon aria-hidden="true" />
                            </Button>
                          }
                          title={t('knowledge.delete')}
                          description={t('knowledge.deleteConfirm', { title: s.title })}
                          confirmLabel={t('knowledge.delete')}
                          cancelLabel={t('knowledge.cancel')}
                          onConfirm={() => remove.mutate(s.id, { onSuccess: () => setNotice(t('knowledge.deleted')) })}
                        />
                      </div>
                    </TableCell>
                  ) : null}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </div>
      <SearchTry />
      <Dialog open={editing !== null} onOpenChange={(o) => (o ? undefined : setEditing(null))}>
        <DialogContent closeLabel={t('knowledge.cancel')} className="max-h-[90vh] overflow-y-auto">
          <DialogTitle>
            {editing?.kind === 'page'
              ? t('knowledge.addPage')
              : editing?.kind === 'pdf'
                ? editing.source
                  ? t('knowledge.pdf.replaceAction')
                  : t('knowledge.uploadPdf')
                : written?.source
                  ? t('knowledge.edit')
                  : editing?.kind === 'faq'
                    ? t('knowledge.newFaq')
                    : t('knowledge.newArticle')}
          </DialogTitle>
          <DialogDescription className="sr-only">{t('knowledge.description')}</DialogDescription>
          {editing?.kind === 'page' ? (
            <PageForm
              busy={addPage.isPending}
              error={addPage.error ? translate(errorMessage(addPage.error)) : undefined}
              serverErrors={Object.fromEntries(
                Object.entries(serverFieldErrors(addPage.error)).map(([k, v]) => [k, t(v)]),
              )}
              onSubmit={(url) =>
                addPage.mutate(url, {
                  onSuccess: () => {
                    setNotice(t('knowledge.pageAdded'));
                    setEditing(null);
                  },
                })
              }
              onCancel={() => setEditing(null)}
            />
          ) : editing?.kind === 'pdf' ? (
            <PdfForm
              replacing={editing.source ? (editing.source.fileName ?? editing.source.title) : null}
              busy={savePdf.isPending}
              error={savePdf.error ? translate(errorMessage(savePdf.error)) : undefined}
              serverErrors={Object.fromEntries(
                Object.entries(serverFieldErrors(savePdf.error)).map(([k, v]) => [k, t(v)]),
              )}
              onSubmit={submitPdf}
              onCancel={() => setEditing(null)}
            />
          ) : written !== null && (written.source === null || full.data) ? (
            <WrittenForm
              key={written.source?.id ?? 'new'}
              kind={written.kind}
              initial={
                full.data
                  ? { title: full.data.title, body: full.data.body, publish: full.data.status === 'published' }
                  : undefined
              }
              busy={save.isPending}
              error={save.error ? translate(errorMessage(save.error)) : undefined}
              serverErrors={Object.fromEntries(
                Object.entries(serverFieldErrors(save.error)).map(([k, v]) => [k, t(v)]),
              )}
              onSubmit={submitWritten}
              onCancel={() => setEditing(null)}
            />
          ) : editing !== null ? (
            <Skeleton className="h-40 w-full" aria-busy="true" />
          ) : null}
          {written?.source && full.data ? (
            <HelpPlacement key={full.data.id} source={full.data} manage={manage} />
          ) : null}
        </DialogContent>
      </Dialog>
    </PageContainer>
  );
}

function EmbeddedLine({ source }: { source: Source }) {
  const { t } = useTranslation();
  const share = embeddedShare(source);
  if (share === null) return null;
  return (
    <span className="block text-xs text-muted-foreground">
      {share >= 1
        ? t('knowledge.embeddedAll')
        : share === 0
          ? t('knowledge.embeddedNone')
          : t('knowledge.embedded', { embedded: source.embedded, chunks: source.chunks })}
    </span>
  );
}

/** Asks the base a question as a customer would, to see what the AI would read. */
function SearchTry() {
  const { t } = useTranslation();
  const [draft, setDraft] = useState('');
  const [asked, setAsked] = useState('');
  const found = useKnowledgeSearch(asked);
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setAsked(draft.trim());
  };
  return (
    <section aria-labelledby="kb-search-title" className="flex flex-col gap-3 border-t pt-4">
      <h2 id="kb-search-title" className="font-medium">
        {t('knowledge.search.title')}
      </h2>
      <form onSubmit={submit} className="flex flex-wrap gap-2">
        <Input
          aria-label={t('knowledge.search.label')}
          placeholder={t('knowledge.search.placeholder')}
          className="max-w-md"
          value={draft}
          maxLength={500}
          onChange={(e) => setDraft(e.target.value)}
        />
        <Button type="submit" variant="outline" disabled={draft.trim() === ''}>
          <SearchIcon aria-hidden="true" />
          {t('knowledge.search.run')}
        </Button>
      </form>
      {asked === '' ? null : found.isPending ? (
        <Skeleton className="h-16 w-full" aria-busy="true" />
      ) : found.isError ? (
        <p role="alert" className="text-sm">
          {t('knowledge.search.error')}
        </p>
      ) : found.data.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('knowledge.search.none')}</p>
      ) : (
        <ol className="flex flex-col gap-2" aria-label={t('knowledge.search.title')}>
          {found.data.map((m) => (
            <li key={`${m.sourceId}|${m.content.slice(0, 80)}`} className="rounded-md border p-2 text-sm">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium">{m.title}</span>
                <Badge variant="outline">{t(`knowledge.search.by.${m.by}`)}</Badge>
              </div>
              <p className="mt-1 line-clamp-3 whitespace-pre-wrap text-muted-foreground">{m.content}</p>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
