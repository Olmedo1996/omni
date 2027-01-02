import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Checkbox } from '@omni/ui/components/checkbox';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormStatus } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Tab, TabList } from '@omni/ui/components/tabs';
import { Link, useNavigate, useSearch } from '@tanstack/react-router';
import { ArrowDownIcon, ArrowUpIcon, CopyIcon, HistoryIcon, PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { usePipelines } from '@/modules/deals';
import { FlowsTab, usePublishedFlows } from '@/modules/flows';
import { useInboxes } from '@/modules/inboxes';
import { useSlaPolicies } from '@/modules/sla';
import { useTeams } from '@/modules/teams';
import { useCompanyMembers } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import type { Rule, RuleFields } from '../../domain/automation';
import type { Choices } from '../components/condition-editor';
import { RuleForm } from '../components/rule-form';
import { RunsList } from '../components/runs-list';
import {
  useCloneRule,
  useDeleteRule,
  useReorder,
  useRules,
  useRuns,
  useSaveRule,
  useSetActive,
  useTestRule,
} from '../hooks/queries';
import { useDateText } from '../view-models/dates';
import { errorMessage, nameInvalid } from '../view-models/messages';

loadLazyTexts();

function useChoices(): Choices {
  const inboxes = (useInboxes(false).data ?? []).map((i) => ({ value: i.id, label: i.name }));
  const people = (useCompanyMembers().data ?? []).map((m) => ({ value: m.userId, label: m.displayName }));
  const teams = (useTeams().data ?? []).map((x) => ({ value: x.id, label: x.name }));
  const policies = (useSlaPolicies().data ?? []).map((p) => ({ value: p.id, label: p.name }));
  const flows = (usePublishedFlows().data ?? []).map((f) => ({ value: f.id, label: f.name }));
  const stages = (usePipelines().data ?? []).flatMap((p) =>
    p.stages.map((s) => ({ value: s.id, label: `${p.name} · ${s.name}` })),
  );
  return { inboxes, people, teams, policies, flows, stages };
}

function History({ rule, onClose }: { rule: Rule; onClose: () => void }) {
  const { t } = useTranslation();
  const date = useDateText();
  const runs = useRuns(rule.id);
  return (
    <Dialog open onOpenChange={(o) => (o ? undefined : onClose())}>
      <DialogContent closeLabel={t('automations.cancel')} className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogTitle>{t('automations.runs.title', { name: rule.name })}</DialogTitle>
        <DialogDescription>{t('automations.runs.description')}</DialogDescription>
        {runs.isPending ? (
          <Skeleton className="h-24 w-full" />
        ) : runs.isError ? (
          <p role="alert" className="text-sm">
            {t('automations.runs.loadError')}
          </p>
        ) : (
          <RunsList
            runs={runs.data.pages.flatMap((p) => p.items)}
            hasMore={runs.hasNextPage}
            loadingMore={runs.isFetchingNextPage}
            onMore={() => void runs.fetchNextPage()}
            date={date}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

const TABS = ['rules', 'flows'] as const;
type TabKey = (typeof TABS)[number];

/**
 * /settings/automations (spec 0031 §9): the rules of the company, in their order, and since
 * spec 0063 the conversation flows in their own tab. Admins only.
 */
export function AutomationsPage() {
  const { t } = useTranslation();
  useDocumentTitle('automations.title');
  const search = useSearch({ strict: false }) as { tab?: string };
  const tab: TabKey = search.tab === 'flows' ? 'flows' : 'rules';
  const navigate = useNavigate();
  return (
    <PageContainer>
      <PageHeader title={t('automations.title')} description={t('automations.description')} />
      <TabList label={t('automations.title')}>
        {TABS.map((k) => (
          <Tab
            key={k}
            selected={tab === k}
            data-testid={`automations-tab-${k}`}
            onSelect={() => void navigate({ to: '/settings/automations', search: { tab: k }, replace: true })}
          >
            {k === 'rules' ? t('flows.rulesTab') : t('flows.tab')}
          </Tab>
        ))}
      </TabList>
      {tab === 'flows' ? <FlowsTab /> : <RulesTab />}
    </PageContainer>
  );
}

/** The rules of the company, in their order. */
function RulesTab() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const date = useDateText();
  const rules = useRules();
  const choices = useChoices();
  const save = useSaveRule();
  const setActive = useSetActive();
  const clone = useCloneRule();
  const remove = useDeleteRule();
  const reorder = useReorder();
  const test = useTestRule();
  const [editing, setEditing] = useState<Rule | 'new' | null>(null);
  const [history, setHistory] = useState<Rule | null>(null);
  const [notice, setNotice] = useState('');
  const rows = rules.data ?? [];
  const failure = setActive.error ?? clone.error ?? remove.error ?? reorder.error;

  const open = (r: Rule | 'new') => {
    save.reset();
    test.reset();
    setEditing(r);
  };
  const submit = (fields: RuleFields) => {
    const current = editing === 'new' ? null : editing;
    save.mutate(
      { rule: current, fields },
      {
        onSuccess: () => {
          setNotice(current ? t('automations.saved') : t('automations.created'));
          setEditing(null);
        },
      },
    );
  };
  const move = (i: number, delta: -1 | 1) => {
    const next = [...rows];
    const [row] = next.splice(i, 1);
    if (!row) return;
    next.splice(i + delta, 0, row);
    reorder.mutate(next);
  };

  return (
    <>
      <div className="flex items-center justify-end gap-3">
        {/* Spec 0050 §9: who changed the rules, in the audit log (the page is for admins). */}
        <Link
          to="/settings/audit"
          search={{ target_type: 'rule' }}
          className="text-sm underline-offset-4 hover:underline"
        >
          {t('common.auditLink')}
        </Link>
        <Button type="button" onClick={() => open('new')}>
          <PlusIcon aria-hidden="true" />
          {t('automations.new')}
        </Button>
      </div>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {failure ? <p role="alert">{translate(errorMessage(failure))}</p> : null}
      {rules.isPending ? (
        <div className="flex flex-col gap-2" aria-busy="true">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-10 w-full" />
          ))}
        </div>
      ) : rules.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {translate(errorMessage(rules.error))}
          <Button type="button" size="sm" variant="outline" onClick={() => void rules.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : rows.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('automations.empty')}</EmptyTitle>
            <EmptyDescription>{t('automations.emptyHint')}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <Table>
          <TableCaption className="sr-only">{t('automations.title')}</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t('automations.columns.order')}</TableHead>
              <TableHead scope="col">{t('automations.columns.rule')}</TableHead>
              <TableHead scope="col">{t('automations.columns.active')}</TableHead>
              <TableHead scope="col">{t('automations.columns.lastActed')}</TableHead>
              <TableHead scope="col" className="text-right">
                {t('automations.columns.actions')}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r, i) => (
              <TableRow key={r.id}>
                <TableCell>
                  <div className="flex items-center gap-1">
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      disabled={i === 0 || reorder.isPending}
                      aria-label={t('automations.moveUp', { name: r.name })}
                      onClick={() => move(i, -1)}
                    >
                      <ArrowUpIcon aria-hidden="true" />
                    </Button>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      disabled={i === rows.length - 1 || reorder.isPending}
                      aria-label={t('automations.moveDown', { name: r.name })}
                      onClick={() => move(i, 1)}
                    >
                      <ArrowDownIcon aria-hidden="true" />
                    </Button>
                  </div>
                </TableCell>
                <TableCell>
                  <span className="font-medium">{r.name}</span>
                  {r.broken ? (
                    <Badge variant="destructive" className="ml-2" title={t('automations.brokenHint')}>
                      {t('automations.broken')}
                    </Badge>
                  ) : null}
                  <span className="block text-xs text-muted-foreground">{t(`automations.events.${r.event}`)}</span>
                </TableCell>
                <TableCell>
                  <Checkbox
                    checked={r.active}
                    aria-label={t('automations.activeLabel', { name: r.name })}
                    disabled={setActive.isPending}
                    onCheckedChange={(c) => setActive.mutate({ id: r.id, active: c === true })}
                  />
                </TableCell>
                <TableCell className="text-muted-foreground">
                  {r.lastActedAt ? date(r.lastActedAt) : t('automations.never')}
                </TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1">
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={t('automations.history', { name: r.name })}
                      onClick={() => setHistory(r)}
                    >
                      <HistoryIcon aria-hidden="true" />
                    </Button>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={t('automations.clone', { name: r.name })}
                      disabled={clone.isPending}
                      onClick={() =>
                        clone.mutate(
                          { id: r.id, prefix: t('automations.copyPrefix') },
                          { onSuccess: () => setNotice(t('automations.cloned')) },
                        )
                      }
                    >
                      <CopyIcon aria-hidden="true" />
                    </Button>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={t('automations.editName', { name: r.name })}
                      onClick={() => open(r)}
                    >
                      <PencilIcon aria-hidden="true" />
                    </Button>
                    <ConfirmDialog
                      trigger={
                        <Button
                          type="button"
                          size="icon"
                          variant="ghost"
                          aria-label={t('automations.removeName', { name: r.name })}
                        >
                          <Trash2Icon aria-hidden="true" />
                        </Button>
                      }
                      title={t('automations.remove')}
                      description={t('automations.deleteConfirm', { name: r.name })}
                      confirmLabel={t('automations.remove')}
                      cancelLabel={t('automations.cancel')}
                      onConfirm={() => remove.mutate(r.id, { onSuccess: () => setNotice(t('automations.deleted')) })}
                    />
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <Dialog open={editing !== null} onOpenChange={(o) => (o ? undefined : setEditing(null))}>
        <DialogContent closeLabel={t('automations.cancel')} className="max-h-[90vh] overflow-y-auto sm:max-w-3xl">
          <DialogTitle>{editing === 'new' ? t('automations.new') : t('automations.edit')}</DialogTitle>
          <DialogDescription>{t('automations.description')}</DialogDescription>
          {editing !== null ? (
            <RuleForm
              key={editing === 'new' ? 'new' : editing.id}
              initial={editing === 'new' ? undefined : editing}
              choices={choices}
              busy={save.isPending}
              error={save.error && !nameInvalid(save.error) ? translate(errorMessage(save.error)) : undefined}
              nameError={nameInvalid(save.error) ? translate(errorMessage(save.error)) : undefined}
              testing={test.isPending}
              testResult={test.data}
              testError={test.error ? translate(errorMessage(test.error)) : undefined}
              onTest={(fields) => test.mutate(fields)}
              onSubmit={submit}
              onCancel={() => setEditing(null)}
            />
          ) : null}
        </DialogContent>
      </Dialog>
      {history ? <History rule={history} onClose={() => setHistory(null)} /> : null}
    </>
  );
}
