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
import { PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';
import { byScopeThen, type CannedReply, type ReplyFields, type Scope, type ScopeFilter } from '../../domain/reply';
import { ReplyForm } from '../components/reply-form';
import { useDeleteReply, useSaveReply } from '../hooks/mutations';
import { useReplies } from '../hooks/queries';
import { useDateText } from '../view-models/dates';
import { errorMessage, fieldErrors } from '../view-models/messages';

loadLazyTexts();

const FILTERS: readonly ScopeFilter[] = ['all', 'shared', 'mine'];

/** Whether the role manages the shared replies and macros (spec 0024 §15, question 1). */
export function useCanManageShared(): boolean {
  const role = useActiveTenant().data?.role;
  return role === 'admin' || role === 'supervisor';
}

/** /settings/replies (spec 0024 §9): the replies of the company and the person's own. */
export function RepliesPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const date = useDateText();
  useDocumentTitle('replies.settings.title');
  const manager = useCanManageShared();
  const [filter, setFilter] = useState<ScopeFilter>('all');
  const [query, setQuery] = useState('');
  const [editing, setEditing] = useState<CannedReply | 'new' | null>(null);
  const [notice, setNotice] = useState('');
  const replies = useReplies(filter);
  const save = useSaveReply();
  const remove = useDeleteReply();
  const scopes: Scope[] = manager ? ['shared', 'personal'] : ['personal'];
  const canChange = (r: CannedReply) => r.scope === 'personal' || manager;

  const q = query.trim().toLowerCase();
  const rows = [...(replies.data ?? [])]
    .filter((r) => q === '' || `${r.shortcut} ${r.title} ${r.body}`.toLowerCase().includes(q))
    .sort(byScopeThen((r) => r.shortcut));

  const submit = (fields: ReplyFields) => {
    const current = editing === 'new' ? null : editing;
    save.mutate(
      { id: current?.id ?? null, version: current?.version ?? 0, fields },
      {
        onSuccess: () => {
          setNotice(current ? t('replies.settings.saved') : t('replies.settings.created'));
          setEditing(null);
        },
      },
    );
  };

  return (
    <PageContainer>
      <PageHeader title={t('replies.settings.title')} description={t('replies.settings.description')} />
      {manager ? null : <p className="text-sm text-muted-foreground">{t('replies.settings.sharedOnlyHint')}</p>}
      <div className="flex flex-wrap items-center gap-2">
        <fieldset aria-label={t('replies.settings.scope')} className="m-0 flex gap-1 border-0 p-0">
          {FILTERS.map((f) => (
            <Button
              key={f}
              type="button"
              size="sm"
              variant={f === filter ? 'secondary' : 'ghost'}
              aria-pressed={f === filter}
              onClick={() => setFilter(f)}
            >
              {t(`replies.filters.${f}`)}
            </Button>
          ))}
        </fieldset>
        <Input
          className="max-w-64"
          aria-label={t('replies.settings.search')}
          placeholder={t('replies.settings.search')}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
        <Button
          type="button"
          className="ml-auto"
          onClick={() => {
            save.reset();
            setEditing('new');
          }}
        >
          <PlusIcon aria-hidden="true" />
          {t('replies.settings.new')}
        </Button>
      </div>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {remove.error ? <p role="alert">{translate(errorMessage(remove.error))}</p> : null}
      {replies.isPending ? (
        <div className="flex flex-col gap-2" aria-busy="true">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-10 w-full" />
          ))}
        </div>
      ) : replies.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('replies.settings.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void replies.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : rows.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('replies.settings.empty')}</EmptyTitle>
            <EmptyDescription>{t('replies.settings.emptyHint')}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('replies.settings.title')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('replies.settings.shortcut')}</TableHead>
              <TableHead scope="col">{t('replies.settings.titleField')}</TableHead>
              <TableHead scope="col">{t('replies.settings.scope')}</TableHead>
              <TableHead scope="col">{t('replies.settings.updated')}</TableHead>
              <TableHead scope="col" className="text-right">
                {t('replies.settings.actions')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r) => (
              <TableRow key={r.id}>
                <TableCell className="font-mono text-xs">/{r.shortcut}</TableCell>
                <TableCell>
                  <span className="font-medium">{r.title}</span>
                  <span className="block max-w-96 truncate text-xs text-muted-foreground">{r.body}</span>
                </TableCell>
                <TableCell>
                  <Badge variant="outline">{t(`replies.scopes.${r.scope}`)}</Badge>
                </TableCell>
                <TableCell className="text-muted-foreground">{date(r.updatedAt)}</TableCell>
                <TableCell className="text-right">
                  {canChange(r) ? (
                    <div className="flex justify-end gap-1">
                      <Button
                        type="button"
                        size="icon"
                        variant="ghost"
                        aria-label={`${t('replies.settings.edit')} /${r.shortcut}`}
                        onClick={() => {
                          save.reset();
                          setEditing(r);
                        }}
                      >
                        <PencilIcon aria-hidden="true" />
                      </Button>
                      <ConfirmDialog
                        trigger={
                          <Button
                            type="button"
                            size="icon"
                            variant="ghost"
                            aria-label={`${t('replies.settings.delete')} /${r.shortcut}`}
                          >
                            <Trash2Icon aria-hidden="true" />
                          </Button>
                        }
                        title={t('replies.settings.delete')}
                        description={t('replies.settings.deleteConfirm', { shortcut: r.shortcut })}
                        confirmLabel={t('replies.settings.delete')}
                        cancelLabel={t('replies.settings.cancel')}
                        onConfirm={() =>
                          remove.mutate(r.id, { onSuccess: () => setNotice(t('replies.settings.deleted')) })
                        }
                      />
                    </div>
                  ) : null}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <Dialog open={editing !== null} onOpenChange={(o) => (o ? undefined : setEditing(null))}>
        <DialogContent closeLabel={t('replies.settings.cancel')}>
          <DialogTitle>{editing === 'new' ? t('replies.settings.new') : t('replies.settings.edit')}</DialogTitle>
          <DialogDescription className="sr-only">{t('replies.settings.description')}</DialogDescription>
          {editing !== null ? (
            <ReplyForm
              key={editing === 'new' ? 'new' : editing.id}
              initial={editing === 'new' ? undefined : editing}
              scopes={scopes}
              busy={save.isPending}
              error={save.error ? translate(errorMessage(save.error)) : undefined}
              fieldErrors={Object.fromEntries(
                Object.entries(fieldErrors(save.error)).map(([k, v]) => [k, translate(v)]),
              )}
              onSubmit={submit}
              onCancel={() => setEditing(null)}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </PageContainer>
  );
}
