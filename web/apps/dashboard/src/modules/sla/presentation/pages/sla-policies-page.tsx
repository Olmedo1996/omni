import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormStatus } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Link } from '@tanstack/react-router';
import { ArchiveIcon, ArchiveRestoreIcon, PencilIcon, PlusIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import type { Policy, PolicyFields } from '../../domain/sla';
import { PolicyForm } from '../components/policy-form';
import { useArchivePolicy, useSavePolicy } from '../hooks/mutations';
import { usePolicies } from '../hooks/queries';
import { targetsText } from '../view-models/format';
import { errorMessage, serverFieldErrors } from '../view-models/messages';

loadLazyTexts();

/** /settings/sla (spec 0034 §9): the company's policies, for admins. */
export function SlaPoliciesPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  useDocumentTitle('sla.title');
  const [archived, setArchived] = useState(false);
  const [editing, setEditing] = useState<Policy | 'new' | null>(null);
  const [notice, setNotice] = useState('');
  const policies = usePolicies(archived);
  const save = useSavePolicy();
  const archive = useArchivePolicy();
  const rows = [...(policies.data ?? [])].sort((a, b) => a.name.localeCompare(b.name));

  const submit = (fields: PolicyFields) => {
    const current = editing === 'new' ? null : editing;
    save.mutate(
      { id: current?.id ?? null, version: current?.version ?? 0, fields },
      {
        onSuccess: () => {
          setNotice(current ? t('sla.saved') : t('sla.created'));
          setEditing(null);
        },
      },
    );
  };

  return (
    <PageContainer>
      <PageHeader title={t('sla.title')} description={t('sla.description')} />
      <p className="text-sm text-muted-foreground">
        {t('sla.rulesHint')}{' '}
        <Link to="/settings/automations" className="underline underline-offset-4">
          {t('sla.rulesLink')}
        </Link>
      </p>
      <div className="flex flex-wrap items-center gap-3">
        <CheckboxField
          id="sla-show-archived"
          label={t('sla.showArchived')}
          checked={archived}
          onCheckedChange={setArchived}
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
          {t('sla.new')}
        </Button>
      </div>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {archive.error ? <p role="alert">{translate(errorMessage(archive.error))}</p> : null}
      {policies.isPending ? (
        <div className="flex flex-col gap-2" aria-busy="true">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-10 w-full" />
          ))}
        </div>
      ) : policies.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('sla.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void policies.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : rows.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('sla.empty')}</EmptyTitle>
            <EmptyDescription>{t('sla.emptyHint')}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('sla.title')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('sla.table.name')}</TableHead>
              <TableHead scope="col">{t('sla.table.targets')}</TableHead>
              <TableHead scope="col">{t('sla.table.hours')}</TableHead>
              <TableHead scope="col" className="text-right">
                {t('sla.table.actions')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((p) => (
              <TableRow key={p.id}>
                <TableCell>
                  <span className="font-medium">{p.name}</span>
                  {p.archivedAt ? (
                    <Badge variant="outline" className="ml-2">
                      {t('sla.archived')}
                    </Badge>
                  ) : null}
                  {p.description ? (
                    <span className="block max-w-96 truncate text-xs text-muted-foreground">{p.description}</span>
                  ) : null}
                </TableCell>
                <TableCell className="tabular-nums">{targetsText(t, p.targets)}</TableCell>
                <TableCell className="text-muted-foreground">
                  {p.businessHours ? t('sla.hoursBusiness') : t('sla.hoursAll')}
                </TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1">
                    {p.archivedAt ? (
                      <Button
                        type="button"
                        size="icon"
                        variant="ghost"
                        aria-label={`${t('sla.restore')} ${p.name}`}
                        disabled={archive.isPending}
                        onClick={() =>
                          archive.mutate(
                            { id: p.id, archived: false },
                            { onSuccess: () => setNotice(t('sla.restoredNotice')) },
                          )
                        }
                      >
                        <ArchiveRestoreIcon aria-hidden="true" />
                      </Button>
                    ) : (
                      <>
                        <Button
                          type="button"
                          size="icon"
                          variant="ghost"
                          aria-label={`${t('sla.edit')} ${p.name}`}
                          onClick={() => {
                            save.reset();
                            setEditing(p);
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
                              aria-label={`${t('sla.archive')} ${p.name}`}
                            >
                              <ArchiveIcon aria-hidden="true" />
                            </Button>
                          }
                          title={t('sla.archive')}
                          description={t('sla.archiveConfirm', { name: p.name })}
                          confirmLabel={t('sla.archive')}
                          cancelLabel={t('sla.cancel')}
                          onConfirm={() =>
                            archive.mutate(
                              { id: p.id, archived: true },
                              { onSuccess: () => setNotice(t('sla.archivedNotice')) },
                            )
                          }
                        />
                      </>
                    )}
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <Dialog open={editing !== null} onOpenChange={(o) => (o ? undefined : setEditing(null))}>
        <DialogContent closeLabel={t('sla.cancel')}>
          <DialogTitle>{editing === 'new' ? t('sla.new') : t('sla.edit')}</DialogTitle>
          <DialogDescription className="sr-only">{t('sla.description')}</DialogDescription>
          {editing !== null ? (
            <PolicyForm
              key={editing === 'new' ? 'new' : editing.id}
              initial={editing === 'new' ? undefined : editing}
              busy={save.isPending}
              error={save.error ? translate(errorMessage(save.error)) : undefined}
              serverErrors={Object.fromEntries(
                Object.entries(serverFieldErrors(save.error)).map(([k, v]) => [k, t(v)]),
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
