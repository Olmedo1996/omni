import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormStatus } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useTeams } from '@/modules/teams';
import { useCompanyMembers } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { byScopeThen, type Macro, type MacroFields, type Scope } from '../../domain/reply';
import { MacroForm } from '../components/macro-form';
import { useDeleteMacro, useSaveMacro } from '../hooks/mutations';
import { useMacros } from '../hooks/queries';
import { useDateText } from '../view-models/dates';
import { errorMessage, fieldErrors } from '../view-models/messages';
import { useCanManageShared } from './replies-page';

loadLazyTexts();

/** /settings/macros (spec 0024 §9): the macros of the company and the person's own. */
export function MacrosPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const date = useDateText();
  useDocumentTitle('replies.macros.title');
  const manager = useCanManageShared();
  const macros = useMacros();
  const teams = (useTeams().data ?? []).map((x) => ({ value: x.id, label: x.name }));
  const members = (useCompanyMembers().data ?? []).map((m) => ({ value: m.userId, label: m.displayName }));
  const save = useSaveMacro();
  const remove = useDeleteMacro();
  const [editing, setEditing] = useState<Macro | 'new' | null>(null);
  const [notice, setNotice] = useState('');
  const scopes: Scope[] = manager ? ['shared', 'personal'] : ['personal'];
  const canChange = (m: Macro) => m.scope === 'personal' || manager;
  const rows = [...(macros.data ?? [])].sort(byScopeThen((m) => m.name));

  const submit = (fields: MacroFields) => {
    const current = editing === 'new' ? null : editing;
    save.mutate(
      { id: current?.id ?? null, version: current?.version ?? 0, fields },
      {
        onSuccess: () => {
          setNotice(current ? t('replies.settings.saved') : t('replies.macros.created'));
          setEditing(null);
        },
      },
    );
  };

  const nameError = fieldErrors(save.error).name;
  return (
    <PageContainer>
      <PageHeader title={t('replies.macros.title')} description={t('replies.macros.description')} />
      <div className="flex justify-end">
        <Button
          type="button"
          onClick={() => {
            save.reset();
            setEditing('new');
          }}
        >
          <PlusIcon aria-hidden="true" />
          {t('replies.macros.new')}
        </Button>
      </div>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {remove.error ? <p role="alert">{translate(errorMessage(remove.error))}</p> : null}
      {macros.isPending ? (
        <div className="flex flex-col gap-2" aria-busy="true">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-10 w-full" />
          ))}
        </div>
      ) : macros.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('replies.macros.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void macros.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : rows.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('replies.macros.empty')}</EmptyTitle>
            <EmptyDescription>{t('replies.macros.emptyHint')}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('replies.macros.title')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('replies.macros.name')}</TableHead>
              <TableHead scope="col">{t('replies.settings.scope')}</TableHead>
              <TableHead scope="col">{t('replies.settings.updated')}</TableHead>
              <TableHead scope="col" className="text-right">
                {t('replies.settings.actions')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((m) => (
              <TableRow key={m.id}>
                <TableCell>
                  <span className="font-medium">{m.name}</span>
                  <span className="block text-xs text-muted-foreground">
                    {t('replies.macros.actionsCount', { count: m.actions.length })}
                  </span>
                </TableCell>
                <TableCell>
                  <Badge variant="outline">{t(`replies.scopes.${m.scope}`)}</Badge>
                </TableCell>
                <TableCell className="text-muted-foreground">{date(m.updatedAt)}</TableCell>
                <TableCell className="text-right">
                  {canChange(m) ? (
                    <div className="flex justify-end gap-1">
                      <Button
                        type="button"
                        size="icon"
                        variant="ghost"
                        aria-label={`${t('replies.settings.edit')} ${m.name}`}
                        onClick={() => {
                          save.reset();
                          setEditing(m);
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
                            aria-label={`${t('replies.settings.delete')} ${m.name}`}
                          >
                            <Trash2Icon aria-hidden="true" />
                          </Button>
                        }
                        title={t('replies.settings.delete')}
                        description={t('replies.macros.deleteConfirm', { name: m.name })}
                        confirmLabel={t('replies.settings.delete')}
                        cancelLabel={t('replies.settings.cancel')}
                        onConfirm={() =>
                          remove.mutate(m.id, { onSuccess: () => setNotice(t('replies.macros.deleted')) })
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
        <DialogContent closeLabel={t('replies.settings.cancel')} className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
          <DialogTitle>{editing === 'new' ? t('replies.macros.new') : t('replies.settings.edit')}</DialogTitle>
          <DialogDescription>{t('replies.macros.description')}</DialogDescription>
          {editing !== null ? (
            <MacroForm
              key={editing === 'new' ? 'new' : editing.id}
              initial={editing === 'new' ? undefined : editing}
              scopes={scopes}
              teams={teams}
              members={members}
              busy={save.isPending}
              error={save.error ? translate(errorMessage(save.error)) : undefined}
              nameError={nameError ? translate(nameError) : undefined}
              onSubmit={submit}
              onCancel={() => setEditing(null)}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </PageContainer>
  );
}
