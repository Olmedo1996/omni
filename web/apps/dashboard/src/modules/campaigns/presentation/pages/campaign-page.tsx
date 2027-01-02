import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Tab, TabList } from '@omni/ui/components/tabs';
import { TextField } from '@omni/ui/components/text-field';
import { Link, useNavigate, useParams } from '@tanstack/react-router';
import type { TFunction } from 'i18next';
import { ArrowLeftIcon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { hasPermission, useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import {
  actionsOf,
  type Campaign,
  type CampaignAction,
  percent,
  RECIPIENT_STATES,
  type Recipient,
  type RecipientState,
} from '../../domain/campaign';
import { CampaignStateError } from '../../domain/errors';
import { ChoiceCards } from '../components/choice-cards';
import { StatTiles } from '../components/stat-tiles';
import { useCampaignReport, useChangeCampaign, useDeleteCampaign, useRecipients } from '../hooks/queries';
import { reasonText, statusVariant, whenText } from '../view-models/labels';

loadLazyTexts();

/** /campaigns/$id (spec 0059 §9): the report of a campaign, what can be done with it and who got it. */
export function CampaignPage() {
  const { t, i18n } = useTranslation();
  const { campaignId } = useParams({ strict: false }) as { campaignId: string };
  const report = useCampaignReport(campaignId);
  const tenant = useActiveTenant().data;
  const canManage = hasPermission(tenant, 'campaigns.manage');
  const change = useChangeCampaign();
  const del = useDeleteCampaign();
  const navigate = useNavigate();
  const [scheduling, setScheduling] = useState(false);
  const fmt = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });
  useDocumentTitle('campaigns.title');

  if (report.isPending) {
    return (
      <PageContainer>
        <Skeleton className="h-40" />
      </PageContainer>
    );
  }
  if (report.isError || !report.data) {
    return (
      <PageContainer>
        <FormError message={t('campaigns.detail.notFound')} />
      </PageContainer>
    );
  }
  const r = report.data;
  const c = r.campaign;
  const act = (action: CampaignAction, at?: Date | null) =>
    change.mutate({ campaign: c, action, at }, { onSuccess: () => setScheduling(false) });
  const share = (n: number) => {
    const p = percent(n, r.sent);
    return p === null ? undefined : t('campaigns.report.ofSent', { percent: p });
  };
  const reasons = Object.entries(r.reasons).sort((a, b) => b[1] - a[1]);

  return (
    <PageContainer>
      <Link
        to="/sales/campaigns"
        className="flex w-fit items-center gap-1 text-sm text-muted-foreground hover:underline"
      >
        <ArrowLeftIcon className="size-4" aria-hidden="true" />
        {t('campaigns.detail.back')}
      </Link>
      <PageHeader
        title={c.name}
        description={
          <span className="flex flex-wrap items-center gap-2">
            <Badge variant={statusVariant(c.status)}>{t(`campaigns.status.${c.status}`)}</Badge>
            <span>{whenText(t, c, fmt)}</span>
          </span>
        }
        actions={
          canManage ? (
            <Actions
              campaign={c}
              busy={change.isPending || del.isPending}
              onAct={act}
              onSchedule={() => setScheduling(true)}
              onDelete={() => del.mutate(c, { onSuccess: () => void navigate({ to: '/sales/campaigns' }) })}
            />
          ) : null
        }
      />
      {c.pauseReason && c.status === 'paused' ? (
        <FormError
          message={t(`campaigns.pause.${c.pauseReason === 'inbox_gone' ? 'inbox_gone' : 'too_many_failures'}`)}
        />
      ) : null}
      {change.error ? (
        <FormError
          message={
            change.error instanceof CampaignStateError
              ? t('campaigns.detail.stateError')
              : t('campaigns.editor.errors.generic')
          }
        />
      ) : null}

      <dl className="flex flex-wrap gap-x-6 gap-y-1 text-sm text-muted-foreground">
        <div>
          <dt className="sr-only">
            {t(c.channel === 'email' ? 'campaigns.editor.subject' : 'campaigns.editor.template')}
          </dt>
          <dd>
            {c.channel === 'email'
              ? t('campaigns.detail.email', { subject: c.emailSubject })
              : t('campaigns.detail.template', { name: c.templateName, language: c.templateLanguage })}
          </dd>
        </div>
        <div>
          <dt className="sr-only">{t('campaigns.detail.audience')}</dt>
          <dd>
            {c.audienceFilter && c.audienceFilter !== '{"conditions":[]}'
              ? t('campaigns.detail.audienceFiltered')
              : t('campaigns.detail.audienceAll')}
            {' · '}
            {c.consentMode === 'granted'
              ? t('campaigns.detail.consentGranted')
              : t('campaigns.detail.consentNotRevoked')}
          </dd>
        </div>
        <div>
          <dt className="sr-only">{t('campaigns.editor.rate')}</dt>
          <dd>{t('campaigns.detail.rate', { count: c.ratePerMinute })}</dd>
        </div>
      </dl>

      {c.status !== 'draft' ? (
        <section aria-labelledby="campaign-report" className="flex flex-col gap-3">
          <h2 id="campaign-report" className="font-semibold">
            {t('campaigns.report.title')}
          </h2>
          <StatTiles
            items={[
              { label: t('campaigns.report.total'), value: r.total },
              { label: t('campaigns.report.sent'), value: r.sent },
              { label: t('campaigns.report.delivered'), value: r.delivered, note: share(r.delivered) },
              { label: t('campaigns.report.read'), value: r.read, note: share(r.read) },
              { label: t('campaigns.report.replied'), value: r.replied, note: share(r.replied) },
              { label: t('campaigns.report.failed'), value: r.failed },
              { label: t('campaigns.report.skipped'), value: r.skipped },
              { label: t('campaigns.report.pending'), value: r.pending + r.sending },
            ]}
          />
          {reasons.length > 0 ? (
            <div className="flex flex-col gap-1 text-sm">
              <h3 className="font-medium">{t('campaigns.report.reasons')}</h3>
              <ul className="flex flex-col gap-0.5 text-muted-foreground">
                {reasons.map(([k, n]) => (
                  <li key={k} className="flex max-w-md justify-between gap-4">
                    <span>{reasonText(t, k)}</span>
                    <span className="tabular-nums">{n}</span>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
          <Recipients id={c.id} fmt={fmt} />
        </section>
      ) : null}

      <ScheduleDialog
        open={scheduling}
        onOpenChange={setScheduling}
        busy={change.isPending}
        onConfirm={(at) => act('schedule', at)}
      />
    </PageContainer>
  );
}

function Actions({
  campaign: c,
  busy,
  onAct,
  onSchedule,
  onDelete,
}: {
  campaign: Campaign;
  busy: boolean;
  onAct: (a: CampaignAction) => void;
  onSchedule: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  const actions = actionsOf(c.status);
  return (
    <>
      {c.status === 'draft' ? (
        <>
          <Button variant="outline" asChild>
            <Link to="/sales/campaigns/$campaignId/edit" params={{ campaignId: c.id }}>
              {t('campaigns.detail.edit')}
            </Link>
          </Button>
          <ConfirmDialog
            trigger={
              <Button variant="ghost" disabled={busy}>
                {t('campaigns.detail.delete')}
              </Button>
            }
            title={t('campaigns.detail.deleteTitle')}
            description={t('campaigns.detail.deleteText')}
            confirmLabel={t('campaigns.detail.deleteConfirm')}
            cancelLabel={t('campaigns.detail.keep')}
            onConfirm={onDelete}
          />
        </>
      ) : null}
      {actions.includes('schedule') ? (
        <Button onClick={onSchedule} disabled={busy}>
          {t('campaigns.detail.schedule')}
        </Button>
      ) : null}
      {actions.includes('pause') ? (
        <Button variant="outline" onClick={() => onAct('pause')} disabled={busy}>
          {t('campaigns.detail.pause')}
        </Button>
      ) : null}
      {actions.includes('resume') ? (
        <Button onClick={() => onAct('resume')} disabled={busy}>
          {t('campaigns.detail.resume')}
        </Button>
      ) : null}
      {actions.includes('cancel') ? (
        <ConfirmDialog
          trigger={
            <Button variant="ghost" disabled={busy}>
              {t('campaigns.detail.cancel')}
            </Button>
          }
          title={t('campaigns.detail.cancelTitle')}
          description={t('campaigns.detail.cancelText')}
          confirmLabel={t('campaigns.detail.cancelConfirm')}
          cancelLabel={t('campaigns.detail.keep')}
          onConfirm={() => onAct('cancel')}
        />
      ) : null}
    </>
  );
}

type When = 'now' | 'later';

/** The date as the datetime-local input reads it, in the person's own time. */
function localValue(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function ScheduleDialog({
  open,
  onOpenChange,
  busy,
  onConfirm,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  busy: boolean;
  onConfirm: (at: Date | null) => void;
}) {
  const { t } = useTranslation();
  const [when, setWhen] = useState<When>('now');
  const [at, setAt] = useState(() => localValue(new Date(Date.now() + 60 * 60 * 1000)));
  const submit = (e: FormEvent) => {
    e.preventDefault();
    onConfirm(when === 'now' ? null : new Date(at));
  };
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t('campaigns.detail.keep')}>
        <DialogTitle>{t('campaigns.schedule.title')}</DialogTitle>
        <DialogDescription>{t('campaigns.schedule.description')}</DialogDescription>
        <form className="flex flex-col gap-4" onSubmit={submit}>
          <ChoiceCards<When>
            name="campaign-when"
            legend={t('campaigns.schedule.title')}
            value={when}
            onChange={setWhen}
            choices={[
              { value: 'now', label: t('campaigns.schedule.now') },
              { value: 'later', label: t('campaigns.schedule.later') },
            ]}
          />
          {when === 'later' ? (
            <TextField
              id="campaign-at"
              type="datetime-local"
              label={t('campaigns.schedule.at')}
              value={at}
              onChange={(e) => setAt(e.target.value)}
            />
          ) : null}
          <Button type="submit" disabled={busy}>
            {when === 'now' ? t('campaigns.schedule.confirmNow') : t('campaigns.schedule.confirm')}
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function stateText(t: TFunction, r: Recipient): string {
  if (r.replied) return t('campaigns.recipients.replied');
  const d = r.delivery;
  if (r.status === 'sent' && (d === 'delivered' || d === 'read' || d === 'failed' || d === 'unknown')) {
    return t(`campaigns.recipients.delivery.${d}`);
  }
  return t(`campaigns.recipients.status.${r.status}`);
}

function Recipients({ id, fmt }: { id: string; fmt: Intl.DateTimeFormat }) {
  const { t } = useTranslation();
  const [state, setState] = useState<RecipientState>('');
  const list = useRecipients(id, state);
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  return (
    <section aria-labelledby="campaign-recipients" className="flex flex-col gap-3">
      <h3 id="campaign-recipients" className="font-medium">
        {t('campaigns.recipients.title')}
      </h3>
      <TabList label={t('campaigns.recipients.filter')} variant="segmented">
        {RECIPIENT_STATES.map((s) => (
          <Tab key={s || 'all'} selected={state === s} onSelect={() => setState(s)}>
            {t(`campaigns.recipients.states.${s || 'all'}`)}
          </Tab>
        ))}
      </TabList>
      {list.isPending ? (
        <Skeleton className="h-24" />
      ) : items.length === 0 ? (
        <FormStatus>{t('campaigns.recipients.empty')}</FormStatus>
      ) : (
        <div className="rounded-xl border">
          <Table>
            <TableCaption className="sr-only">{t('campaigns.recipients.title')}</TableCaption>
            <TableHeader>
              <TableRow>
                <TableHead>{t('campaigns.recipients.columns.contact')}</TableHead>
                <TableHead>{t('campaigns.recipients.columns.state')}</TableHead>
                <TableHead>{t('campaigns.recipients.columns.when')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((r) => (
                <TableRow key={r.id}>
                  <TableCell>
                    {r.conversationId ? (
                      <Link
                        to="/c/$conversationId"
                        params={{ conversationId: r.conversationId }}
                        className="hover:underline"
                        aria-label={t('campaigns.recipients.open')}
                      >
                        {r.contactName || t('campaigns.recipients.unnamed')}
                      </Link>
                    ) : (
                      <Link to="/contacts/$contactId" params={{ contactId: r.contactId }} className="hover:underline">
                        {r.contactName || t('campaigns.recipients.unnamed')}
                      </Link>
                    )}
                  </TableCell>
                  <TableCell>
                    <span>{stateText(t, r)}</span>
                    {r.reason ? (
                      <span className="block text-xs text-muted-foreground">{reasonText(t, r.reason)}</span>
                    ) : null}
                  </TableCell>
                  <TableCell className="text-muted-foreground">{r.sentAt ? fmt.format(r.sentAt) : null}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
      {list.hasNextPage ? (
        <Button
          type="button"
          variant="outline"
          onClick={() => void list.fetchNextPage()}
          disabled={list.isFetchingNextPage}
        >
          {t('campaigns.more')}
        </Button>
      ) : null}
    </section>
  );
}
