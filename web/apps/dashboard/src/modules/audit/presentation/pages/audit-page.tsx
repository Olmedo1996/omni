import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { TextField } from '@omni/ui/components/text-field';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { DownloadIcon } from 'lucide-react';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { type AuditEntry, type AuditFilter, actorsOf, valueText } from '../../domain/audit';
import { AuditRateLimitedError } from '../../domain/errors';
import { useAuditActions, useAuditExport, useAuditLog } from '../hooks/queries';
import type { AuditSearch } from '../routes';
import { downloadText, exportName } from '../view-models/download';

loadLazyTexts();

const ALL = 'all';

/** /settings/audit (spec 0050 §9): who changed what in the company, for admins. */
export function AuditPage() {
  const { t, i18n } = useTranslation();
  useDocumentTitle('audit.title');
  const search = useSearch({ strict: false }) as AuditSearch;
  const navigate = useNavigate();
  const filter: AuditFilter = useMemo(
    () => ({
      actorId: search.actor_id,
      action: search.action,
      targetType: search.target_type,
      targetId: search.target_id,
      from: search.from,
      to: search.to,
    }),
    [search.actor_id, search.action, search.target_type, search.target_id, search.from, search.to],
  );
  const log = useAuditLog(filter);
  const actions = useAuditActions();
  const exporter = useAuditExport();
  const [open, setOpen] = useState<AuditEntry | null>(null);
  const [notice, setNotice] = useState('');
  const when = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });

  const set = (patch: Partial<AuditSearch>) =>
    void navigate({ to: '/settings/audit', search: { ...search, ...patch }, replace: true });
  const filtered = Object.values(filter).some(Boolean);
  const items = log.data?.pages.flatMap((p) => p.items) ?? [];
  // People who acted, from what is loaded; the one in the filter stays even if not loaded.
  const actors = actorsOf(items);
  if (filter.actorId && !actors.some((a) => a.id === filter.actorId)) {
    actors.push({ id: filter.actorId, label: filter.actorId });
  }
  const what = (e: AuditEntry) => t(`audit.actions.${e.action}`, { defaultValue: e.action });

  const doExport = () => {
    setNotice('');
    exporter.mutate(filter, {
      onSuccess: (csv) => {
        downloadText(exportName(), csv);
        setNotice(t('audit.exported'));
      },
    });
  };

  return (
    <PageContainer>
      <PageHeader title={t('audit.title')} description={t('audit.description')} />
      <section aria-label={t('audit.filters.label')} className="flex flex-wrap items-end gap-3">
        <div className="w-56">
          <SelectField
            id="audit-actor"
            label={t('audit.filters.actor')}
            options={[
              { value: ALL, label: t('audit.filters.allActors') },
              ...actors.map((a) => ({ value: a.id, label: a.label })),
            ]}
            value={filter.actorId ?? ALL}
            onValueChange={(v) => set({ actor_id: v === ALL ? undefined : v })}
          />
        </div>
        <div className="w-64">
          <SelectField
            id="audit-action"
            label={t('audit.filters.action')}
            options={[
              { value: ALL, label: t('audit.filters.allActions') },
              ...(actions.data ?? []).map((a) => ({
                value: a.action,
                label: t(`audit.actions.${a.action}`, { defaultValue: a.action }),
              })),
            ]}
            value={filter.action ?? ALL}
            onValueChange={(v) => set({ action: v === ALL ? undefined : v })}
          />
        </div>
        <div className="w-40">
          <TextField
            id="audit-from"
            type="date"
            label={t('audit.filters.from')}
            value={filter.from ?? ''}
            max={filter.to}
            onChange={(e) => set({ from: e.target.value || undefined })}
          />
        </div>
        <div className="w-40">
          <TextField
            id="audit-to"
            type="date"
            label={t('audit.filters.to')}
            value={filter.to ?? ''}
            min={filter.from}
            onChange={(e) => set({ to: e.target.value || undefined })}
          />
        </div>
        {filtered ? (
          <Button variant="ghost" onClick={() => void navigate({ to: '/settings/audit', search: {}, replace: true })}>
            {t('audit.filters.clear')}
          </Button>
        ) : null}
        <div className="ml-auto">
          <Button variant="outline" onClick={doExport} disabled={exporter.isPending}>
            <DownloadIcon aria-hidden />
            {exporter.isPending ? t('audit.exporting') : t('audit.export')}
          </Button>
        </div>
      </section>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {exporter.isError ? (
        <FormError
          message={exporter.error instanceof AuditRateLimitedError ? t('audit.rateLimited') : t('audit.exportError')}
        />
      ) : null}
      {log.isPending ? (
        <Skeleton className="h-40 w-full" />
      ) : log.isError ? (
        <p role="alert" className="text-sm">
          {log.error instanceof AuditRateLimitedError ? t('audit.rateLimited') : t('audit.loadError')}
        </p>
      ) : items.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{filtered ? t('audit.emptyFiltered') : t('audit.empty')}</EmptyTitle>
            {filtered ? null : <EmptyDescription>{t('audit.emptyHint')}</EmptyDescription>}
          </EmptyHeader>
        </Empty>
      ) : (
        <>
          <Table>
            <TableCaption className="sr-only">{t('audit.title')}</TableCaption>
            <TableHeader>
              <TableRow>
                <TableHead>{t('audit.columns.who')}</TableHead>
                <TableHead>{t('audit.columns.what')}</TableHead>
                <TableHead>{t('audit.columns.when')}</TableHead>
                <TableHead>{t('audit.columns.ip')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((e) => (
                <TableRow key={e.id}>
                  <TableCell>
                    <span className="font-medium">{e.actorLabel}</span>
                    {e.actorType === 'user' ? null : (
                      <Badge variant="secondary" className="ml-2">
                        {t(`audit.actors.${e.actorType}`)}
                      </Badge>
                    )}
                  </TableCell>
                  <TableCell>
                    <button
                      type="button"
                      className="text-left underline-offset-4 hover:underline"
                      aria-label={t('audit.open', { what: what(e) })}
                      onClick={() => setOpen(e)}
                    >
                      {what(e)}
                      {e.targetLabel ? (
                        <span className="block text-muted-foreground text-xs">{e.targetLabel}</span>
                      ) : null}
                    </button>
                  </TableCell>
                  <TableCell>
                    <time dateTime={e.at.toISOString()}>{when.format(e.at)}</time>
                  </TableCell>
                  <TableCell className="font-mono text-xs">{e.ip ?? ''}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {log.hasNextPage ? (
            <div className="flex justify-center">
              <Button variant="outline" onClick={() => void log.fetchNextPage()} disabled={log.isFetchingNextPage}>
                {t('audit.more')}
              </Button>
            </div>
          ) : null}
        </>
      )}
      <Dialog open={open !== null} onOpenChange={(o) => (o ? null : setOpen(null))}>
        <DialogContent closeLabel={t('audit.detail.close')}>
          <DialogTitle>{t('audit.detail.title')}</DialogTitle>
          <DialogDescription>{open ? what(open) : ''}</DialogDescription>
          {open ? <Detail entry={open} when={when.format(open.at)} /> : null}
        </DialogContent>
      </Dialog>
    </PageContainer>
  );
}

/** The detail of one entry: who, on what, when, from where, and each field before and after. */
function Detail({ entry, when }: { entry: AuditEntry; when: string }) {
  const { t } = useTranslation();
  const fields = Object.entries(entry.changes).sort(([a], [b]) => a.localeCompare(b));
  return (
    <div className="flex flex-col gap-4 text-sm">
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
        <dt className="text-muted-foreground">{t('audit.detail.who')}</dt>
        <dd>
          {entry.actorLabel} · {t(`audit.actors.${entry.actorType}`)}
        </dd>
        {entry.targetLabel ? (
          <>
            <dt className="text-muted-foreground">{t('audit.detail.target')}</dt>
            <dd>{entry.targetLabel}</dd>
          </>
        ) : null}
        <dt className="text-muted-foreground">{t('audit.detail.when')}</dt>
        <dd>{when}</dd>
        <dt className="text-muted-foreground">{t('audit.detail.ip')}</dt>
        <dd className="font-mono">{entry.ip ?? t('audit.detail.noIp')}</dd>
        {entry.userAgent ? (
          <>
            <dt className="text-muted-foreground">{t('audit.detail.userAgent')}</dt>
            <dd className="break-all">{entry.userAgent}</dd>
          </>
        ) : null}
      </dl>
      <section aria-label={t('audit.detail.changes')}>
        {fields.length === 0 ? (
          <p className="text-muted-foreground">{t('audit.detail.noChanges')}</p>
        ) : (
          <Table>
            <TableCaption className="sr-only">{t('audit.detail.changes')}</TableCaption>
            <TableHeader>
              <TableRow>
                <TableHead>{t('audit.detail.field')}</TableHead>
                <TableHead>{t('audit.detail.before')}</TableHead>
                <TableHead>{t('audit.detail.after')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {fields.map(([name, c]) => (
                <TableRow key={name}>
                  <TableCell className="font-mono text-xs">{name}</TableCell>
                  {c.changed ? (
                    <TableCell colSpan={2}>{t('audit.detail.secret')}</TableCell>
                  ) : (
                    <>
                      <TableCell className="break-all">{valueText(c.old)}</TableCell>
                      <TableCell className="break-all">{valueText(c.new)}</TableCell>
                    </>
                  )}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </section>
    </div>
  );
}
