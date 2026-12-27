import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError } from '@omni/ui/components/form-alert';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { TextField } from '@omni/ui/components/text-field';
import { Link, useNavigate } from '@tanstack/react-router';
import { ArchiveIcon, ArchiveRestoreIcon, PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { FlowForbiddenError, FlowHasRunsError } from '../../domain/errors';
import { blankGraph, type FlowSummary, LIMITS } from '../../domain/flow';
import { useArchiveFlow, useCreateFlow, useDeleteFlow, useFlows } from '../hooks/queries';
import { useDateText } from '../view-models/dates';

loadLazyTexts();

function CreateDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const create = useCreateFlow();
  const [name, setName] = useState('');
  const [error, setError] = useState<string>();
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const v = name.trim();
    if (!v) return setError(t('flows.create.nameRequired'));
    if (v.length > LIMITS.name) return setError(t('flows.create.nameTooLong'));
    try {
      const f = await create.mutateAsync({ name: v, graph: blankGraph() });
      onClose();
      void navigate({ to: '/settings/automations/flows/$flowId', params: { flowId: f.id } });
    } catch (err) {
      setError(err instanceof FlowForbiddenError ? t('flows.errors.forbidden') : t('flows.errors.generic'));
    }
  };
  return (
    <Dialog open onOpenChange={(o) => (o ? undefined : onClose())}>
      <DialogContent closeLabel={t('flows.create.cancel')}>
        <DialogTitle>{t('flows.create.title')}</DialogTitle>
        <DialogDescription>{t('flows.create.description')}</DialogDescription>
        <form className="flex flex-col gap-4" onSubmit={(e) => void submit(e)} noValidate>
          <TextField
            id="flow-name"
            label={t('flows.create.name')}
            value={name}
            maxLength={LIMITS.name}
            error={error}
            autoFocus
            onChange={(e) => {
              setName(e.target.value);
              setError(undefined);
            }}
          />
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              {t('flows.create.cancel')}
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {t('flows.create.submit')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** The Flows tab of Automations (spec 0063 §9): the company's flows and their state. */
export function FlowsTab() {
  const { t } = useTranslation();
  const date = useDateText();
  const [archived, setArchived] = useState(false);
  const flows = useFlows(archived);
  const archive = useArchiveFlow();
  const del = useDeleteFlow();
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState<string>();

  const status = (f: FlowSummary) =>
    f.status === 'archived'
      ? t('flows.status.archived')
      : f.status === 'published'
        ? t('flows.status.published', { version: f.publishedVersion })
        : t('flows.status.draft');

  const toggle = async (f: FlowSummary) => {
    setError(undefined);
    try {
      await archive.mutateAsync({ id: f.id, archived: f.status !== 'archived' });
    } catch {
      setError(t('flows.errors.generic'));
    }
  };

  const remove = async (f: FlowSummary) => {
    setError(undefined);
    try {
      await del.mutateAsync(f.id);
    } catch (e) {
      setError(e instanceof FlowHasRunsError ? t('flows.list.hasRuns') : t('flows.errors.generic'));
    }
  };

  return (
    <section className="flex flex-col gap-4" aria-label={t('flows.title')}>
      <div className="flex flex-wrap items-center gap-3">
        <p className="min-w-0 flex-1 text-sm text-muted-foreground">{t('flows.description')}</p>
        <CheckboxField
          id="flows-archived"
          label={t('flows.list.showArchived')}
          checked={archived}
          onCheckedChange={setArchived}
        />
        <Button type="button" onClick={() => setCreating(true)}>
          <PlusIcon aria-hidden="true" />
          {t('flows.list.new')}
        </Button>
      </div>
      <FormError message={error} />
      {flows.isPending ? (
        <Skeleton className="h-32 w-full" />
      ) : flows.isError ? (
        <p role="alert" className="text-sm">
          {flows.error instanceof FlowForbiddenError ? t('flows.errors.forbidden') : t('flows.list.loadError')}
        </p>
      ) : flows.data.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{archived ? t('flows.list.emptyArchived') : t('flows.list.empty')}</EmptyTitle>
            {archived ? null : <EmptyDescription>{t('flows.list.emptyHint')}</EmptyDescription>}
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('flows.list.caption')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead>{t('flows.list.name')}</TableHead>
              <TableHead>{t('flows.list.status')}</TableHead>
              <TableHead>{t('flows.list.running')}</TableHead>
              <TableHead>{t('flows.list.updated')}</TableHead>
              <TableHead className="text-right">{t('flows.list.actions')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {flows.data.map((f) => (
              <TableRow key={f.id} data-testid={`flow-row-${f.id}`}>
                <TableCell>
                  <Link
                    to="/settings/automations/flows/$flowId"
                    params={{ flowId: f.id }}
                    className="font-medium underline-offset-4 hover:underline"
                  >
                    {f.name}
                  </Link>
                  {f.description ? <p className="line-clamp-1 text-xs text-muted-foreground">{f.description}</p> : null}
                </TableCell>
                <TableCell>
                  <Badge variant={f.status === 'published' ? 'default' : 'secondary'}>{status(f)}</Badge>
                </TableCell>
                <TableCell>{t('flows.list.runs', { count: f.activeRuns })}</TableCell>
                <TableCell className="text-sm text-muted-foreground">{date(f.updatedAt)}</TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1">
                    <Button asChild size="icon" variant="ghost" aria-label={t('flows.list.edit', { name: f.name })}>
                      <Link to="/settings/automations/flows/$flowId" params={{ flowId: f.id }}>
                        <PencilIcon aria-hidden="true" />
                      </Link>
                    </Button>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={
                        f.status === 'archived'
                          ? t('flows.list.restore', { name: f.name })
                          : t('flows.list.archive', { name: f.name })
                      }
                      onClick={() => void toggle(f)}
                    >
                      {f.status === 'archived' ? (
                        <ArchiveRestoreIcon aria-hidden="true" />
                      ) : (
                        <ArchiveIcon aria-hidden="true" />
                      )}
                    </Button>
                    <ConfirmDialog
                      trigger={
                        <Button
                          type="button"
                          size="icon"
                          variant="ghost"
                          aria-label={t('flows.list.remove', { name: f.name })}
                        >
                          <Trash2Icon aria-hidden="true" />
                        </Button>
                      }
                      title={t('flows.list.removeTitle', { name: f.name })}
                      description={t('flows.list.removeDescription')}
                      confirmLabel={t('flows.list.removeConfirm')}
                      cancelLabel={t('flows.create.cancel')}
                      onConfirm={() => void remove(f)}
                    />
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {creating ? <CreateDialog onClose={() => setCreating(false)} /> : null}
    </section>
  );
}
