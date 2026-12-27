import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Field, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@omni/ui/components/sheet';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCompanyMembers } from '@/modules/tenancy';
import { formatDateTime } from '@/shared/i18n/format';

import {
  amountInput,
  type Deal,
  type DealEvent,
  NOTES_MAX,
  type Pipeline,
  parseAmount,
  type Stage,
  TITLE_MAX,
} from '../../domain/deal';
import { LostReasonDialog } from '../components/lost-reason-dialog';
import { useDeal, useDealEvents, useDeleteDeal, useMoveDeal, useUpdateDeal } from '../hooks/queries';
import { dealErrors, money } from '../view-models/labels';

/**
 * The side panel of a deal (spec 0060 §9): its fields in a grid, win, lose (with a reason),
 * reopen and delete, links to its contact and conversation, and its history of stages.
 */
export function DealSheet({
  dealId,
  pipelines,
  canWrite,
  onClose,
}: {
  dealId: string | null;
  pipelines: readonly Pipeline[];
  canWrite: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const deal = useDeal(dealId);
  const d = deal.data;
  const pipeline = d ? pipelines.find((p) => p.id === d.pipelineId) : undefined;
  return (
    <Sheet open={dealId !== null} onOpenChange={(o) => (o ? null : onClose())}>
      <SheetContent side="right" closeLabel={t('deals.sheet.close')} className="w-full overflow-y-auto sm:max-w-xl">
        <SheetHeader>
          <SheetTitle>{d?.title ?? t('deals.sheet.title')}</SheetTitle>
          <SheetDescription>
            {d && pipeline
              ? t('deals.sheet.stageIn', {
                  stage: pipeline.stages.find((s) => s.id === d.stageId)?.name ?? '',
                  pipeline: pipeline.name,
                })
              : t('deals.sheet.title')}
          </SheetDescription>
        </SheetHeader>
        <div className="flex flex-col gap-6 px-4 pb-6">
          {deal.isPending ? (
            <div className="flex flex-col gap-2" aria-busy="true">
              <Skeleton className="h-9" />
              <Skeleton className="h-9" />
              <Skeleton className="h-24" />
            </div>
          ) : !d ? (
            <FormError message={t('deals.sheet.notFound')} />
          ) : (
            <DealDetails
              key={`${d.id}-${d.version}`}
              deal={d}
              pipeline={pipeline}
              canWrite={canWrite}
              onDeleted={onClose}
            />
          )}
          {d && pipeline ? <History dealId={d.id} stages={pipeline.stages} /> : null}
        </div>
      </SheetContent>
    </Sheet>
  );
}

function DealDetails({
  deal,
  pipeline,
  canWrite,
  onDeleted,
}: {
  deal: Deal;
  pipeline: Pipeline | undefined;
  canWrite: boolean;
  onDeleted: () => void;
}) {
  const { t, i18n } = useTranslation();
  const members = useCompanyMembers().data ?? [];
  const update = useUpdateDeal();
  const move = useMoveDeal();
  const remove = useDeleteDeal();
  const [title, setTitle] = useState(deal.title);
  const [amount, setAmount] = useState(amountInput(deal.amountCents));
  const [closeOn, setCloseOn] = useState(deal.expectedCloseOn ?? '');
  const [owner, setOwner] = useState(deal.ownerId ?? 'none');
  const [notes, setNotes] = useState(deal.notes);
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [saved, setSaved] = useState(false);
  const [losing, setLosing] = useState(false);
  const stages = pipeline?.stages ?? [];
  const won = stages.find((s) => s.kind === 'won');
  const lost = stages.find((s) => s.kind === 'lost');
  const firstOpen = stages.find((s) => s.kind === 'open');
  const currency = pipeline?.currency ?? 'USD';

  function save() {
    const cents = parseAmount(amount);
    const p: Record<string, string> = {};
    if (title.trim() === '') p.title = t('deals.errors.titleRequired');
    if (cents === null) p.amount = t('deals.errors.amount');
    setProblems(p);
    if (Object.keys(p).length > 0 || cents === null) return;
    update.mutate(
      {
        deal,
        changes: {
          title,
          amountCents: cents,
          expectedCloseOn: closeOn || null,
          notes,
          ownerId: owner === 'none' ? null : owner,
        },
      },
      { onSuccess: () => setSaved(true) },
    );
  }

  const go = (to: Stage, lostReason?: string) =>
    move.mutate({ deal, move: { stageId: to.id, lostReason }, index: 0 }, { onSuccess: () => setLosing(false) });

  const failure = update.error ?? move.error ?? remove.error;
  const server = failure ? dealErrors(t, failure) : { fields: {} as Record<string, string> };
  const err = (f: string) => problems[f] ?? server.fields[f];
  const ownerOptions = [
    { value: 'none', label: t('deals.fields.ownerNone') },
    ...members.map((m) => ({ value: m.userId, label: m.displayName })),
  ];
  if (deal.ownerId && !members.some((m) => m.userId === deal.ownerId)) {
    ownerOptions.push({ value: deal.ownerId, label: deal.ownerName });
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant={deal.status === 'won' ? 'default' : deal.status === 'lost' ? 'destructive' : 'secondary'}>
          {t(`deals.sheet.status.${deal.status}`)}
        </Badge>
        <span className="font-medium tabular-nums">{money(deal.amountCents, currency, i18n.language)}</span>
        {deal.lostReason ? (
          <span className="text-muted-foreground text-sm">
            {t('deals.sheet.lostReason', { reason: deal.lostReason })}
          </span>
        ) : null}
      </div>
      <div className="flex flex-wrap gap-2 text-sm">
        <Link
          to="/contacts/$contactId"
          params={{ contactId: deal.contactId }}
          className="underline-offset-4 hover:underline"
        >
          {deal.contactName}
        </Link>
        {deal.conversationId ? (
          <Link
            to="/c/$conversationId"
            params={{ conversationId: deal.conversationId }}
            className="underline-offset-4 hover:underline"
          >
            {t('deals.sheet.conversation')}
          </Link>
        ) : null}
      </div>
      {canWrite ? (
        <div className="flex flex-wrap gap-2">
          {deal.status === 'open' && won ? (
            <Button type="button" size="sm" onClick={() => go(won)} disabled={move.isPending}>
              {t('deals.sheet.won')}
            </Button>
          ) : null}
          {deal.status === 'open' && lost ? (
            <Button type="button" size="sm" variant="outline" onClick={() => setLosing(true)} disabled={move.isPending}>
              {t('deals.sheet.lost')}
            </Button>
          ) : null}
          {deal.status !== 'open' && firstOpen ? (
            <Button type="button" size="sm" variant="outline" onClick={() => go(firstOpen)} disabled={move.isPending}>
              {t('deals.sheet.reopenIn', { stage: firstOpen.name })}
            </Button>
          ) : null}
        </div>
      ) : null}
      <form
        noValidate
        className="grid gap-3 sm:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          save();
        }}
      >
        <fieldset disabled={!canWrite} className="contents">
          <div className="sm:col-span-2">
            <TextField
              id="deal-edit-title"
              label={t('deals.fields.title')}
              value={title}
              maxLength={TITLE_MAX}
              onChange={(e) => {
                setTitle(e.target.value);
                setSaved(false);
              }}
              error={err('title')}
            />
          </div>
          <Field data-invalid={err('amount') ? true : undefined}>
            <FieldLabel htmlFor="deal-edit-amount">{`${t('deals.fields.amount')} (${currency})`}</FieldLabel>
            <input
              id="deal-edit-amount"
              inputMode="decimal"
              value={amount}
              aria-invalid={err('amount') ? true : undefined}
              onChange={(e) => {
                setAmount(e.target.value);
                setSaved(false);
              }}
              className="h-9 w-full rounded-md border bg-transparent px-3 text-sm tabular-nums outline-none focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-50"
            />
            <FieldError>{err('amount')}</FieldError>
          </Field>
          <TextField
            id="deal-edit-close-on"
            type="date"
            label={t('deals.fields.closeOn')}
            value={closeOn}
            onChange={(e) => {
              setCloseOn(e.target.value);
              setSaved(false);
            }}
          />
          <div className="sm:col-span-2">
            <SelectField
              id="deal-edit-owner"
              label={t('deals.fields.owner')}
              value={owner}
              onValueChange={(v) => {
                setOwner(v);
                setSaved(false);
              }}
              options={ownerOptions}
              error={err('owner')}
              disabled={!canWrite}
            />
          </div>
          <Field className="sm:col-span-2">
            <FieldLabel htmlFor="deal-edit-notes">{t('deals.fields.notes')}</FieldLabel>
            <Textarea
              id="deal-edit-notes"
              value={notes}
              rows={5}
              maxLength={NOTES_MAX}
              onChange={(e) => {
                setNotes(e.target.value);
                setSaved(false);
              }}
            />
          </Field>
        </fieldset>
        <div className="sm:col-span-2">
          <FormError message={server.form} />
          {saved ? <FormStatus>{t('deals.sheet.saved')}</FormStatus> : null}
        </div>
        {canWrite ? (
          <div className="flex flex-wrap justify-between gap-2 sm:col-span-2">
            <ConfirmDialog
              trigger={
                <Button type="button" variant="ghost" className="text-destructive">
                  {t('deals.sheet.delete')}
                </Button>
              }
              title={t('deals.sheet.deleteTitle')}
              description={t('deals.sheet.deleteDescription')}
              confirmLabel={t('deals.sheet.deleteConfirm')}
              cancelLabel={t('deals.sheet.cancel')}
              onConfirm={() => remove.mutate(deal, { onSuccess: onDeleted })}
            />
            <Button type="submit" disabled={update.isPending}>
              {t('deals.sheet.save')}
            </Button>
          </div>
        ) : null}
      </form>
      <LostReasonDialog
        open={losing}
        onOpenChange={setLosing}
        pending={move.isPending}
        onConfirm={(reason) => (lost ? go(lost, reason) : undefined)}
      />
    </div>
  );
}

function History({ dealId, stages }: { dealId: string; stages: readonly Stage[] }) {
  const { t, i18n } = useTranslation();
  const events = useDealEvents(dealId);
  const name = (id: string | null) => stages.find((s) => s.id === id)?.name ?? t('deals.events.archivedStage');
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  const line = (e: DealEvent) =>
    t(`deals.events.${e.kind}`, {
      actor: e.actorName || t('deals.events.someone'),
      from: name(e.fromStage),
      to: name(e.toStage),
    });
  return (
    <section className="flex flex-col gap-2" aria-labelledby="deal-history">
      <h3 id="deal-history" className="font-medium text-sm">
        {t('deals.sheet.history')}
      </h3>
      {events.isPending ? (
        <Skeleton className="h-12" />
      ) : events.isError ? (
        <p className="text-muted-foreground text-sm">{t('deals.events.error')}</p>
      ) : (events.data ?? []).length === 0 ? (
        <p className="text-muted-foreground text-sm">{t('deals.events.none')}</p>
      ) : (
        <ol className="flex flex-col gap-2 border-l pl-3">
          {(events.data ?? []).map((e) => (
            <li key={e.id} className="flex flex-col text-sm" data-testid="deal-event">
              <span>{line(e)}</span>
              <time className="text-muted-foreground text-xs" dateTime={e.at.toISOString()}>
                {formatDateTime(e.at, i18n.language, timeZone)}
              </time>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
