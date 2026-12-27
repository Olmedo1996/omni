import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { XIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useContactSearch } from '@/modules/contacts';
import { useCurrentUser } from '@/modules/identity';
import { useCompanyMembers } from '@/modules/tenancy';

import { type Deal, NOTES_MAX, type Pipeline, parseAmount, TITLE_MAX } from '../../domain/deal';
import { useCreateDeal } from '../hooks/queries';
import { dealErrors } from '../view-models/labels';

export interface ContactChoice {
  id: string;
  name: string;
}

/**
 * «Nueva oportunidad» (spec 0060 §4): title, contact, pipeline and stage, value, expected close,
 * owner (who creates it by default) and notes, in a two-column grid. From a contact or a
 * conversation the contact is fixed, and from a conversation the deal is linked to it.
 */
export function DealFormDialog({
  open,
  onOpenChange,
  pipelines,
  pipelineId,
  contact,
  conversationId,
  onCreated,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  pipelines: readonly Pipeline[];
  /** The pipeline chosen at first; the default one otherwise. */
  pipelineId?: string;
  contact?: ContactChoice;
  conversationId?: string;
  onCreated?: (d: Deal) => void;
}) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeLabel={t('deals.create.cancel')} className="max-w-2xl">
        <DialogTitle>{t('deals.create.title')}</DialogTitle>
        <DialogDescription>{t('deals.create.description')}</DialogDescription>
        {/* The form lives in the dialog's content, so it starts empty each time the dialog opens. */}
        <DealForm
          pipelines={pipelines}
          pipelineId={pipelineId}
          contact={contact}
          conversationId={conversationId}
          onDone={(d) => {
            onOpenChange(false);
            onCreated?.(d);
          }}
          onCancel={() => onOpenChange(false)}
        />
      </DialogContent>
    </Dialog>
  );
}

function DealForm({
  pipelines,
  pipelineId,
  contact,
  conversationId,
  onDone,
  onCancel,
}: {
  pipelines: readonly Pipeline[];
  pipelineId?: string;
  contact?: ContactChoice;
  conversationId?: string;
  onDone: (d: Deal) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const me = useCurrentUser().data?.id ?? '';
  const members = useCompanyMembers().data ?? [];
  const create = useCreateDeal();
  const first = pipelines.find((p) => p.id === pipelineId) ?? pipelines.find((p) => p.isDefault) ?? pipelines[0];
  const [title, setTitle] = useState('');
  const [picked, setPicked] = useState<ContactChoice | null>(contact ?? null);
  const [search, setSearch] = useState('');
  const [pipeline, setPipeline] = useState(first?.id ?? '');
  const [stage, setStage] = useState('');
  const [amount, setAmount] = useState('');
  const [closeOn, setCloseOn] = useState('');
  const [owner, setOwner] = useState('me');
  const [notes, setNotes] = useState('');
  const [problems, setProblems] = useState<Record<string, string>>({});
  const found = useContactSearch(picked ? '' : search);

  const current = pipelines.find((p) => p.id === pipeline) ?? first;
  const openStages = (current?.stages ?? []).filter((s) => s.kind === 'open');
  const stageId = stage || openStages[0]?.id || '';

  function submit() {
    const p: Record<string, string> = {};
    const cents = parseAmount(amount);
    if (title.trim() === '') p.title = t('deals.errors.titleRequired');
    else if (title.trim().length > TITLE_MAX) p.title = t('deals.errors.titleLong');
    if (!picked) p.contact = t('deals.errors.contact');
    if (cents === null) p.amount = t('deals.errors.amount');
    if (notes.length > NOTES_MAX) p.notes = t('deals.errors.notesLong');
    setProblems(p);
    if (Object.keys(p).length > 0 || !picked || cents === null) return;
    create.mutate(
      {
        title,
        contactId: picked.id,
        pipelineId: current?.id,
        stageId: stageId || undefined,
        conversationId,
        ownerId: owner === 'me' ? undefined : owner,
        amountCents: cents,
        expectedCloseOn: closeOn || null,
        notes,
      },
      {
        onSuccess: onDone,
      },
    );
  }

  const server = create.error ? dealErrors(t, create.error) : { fields: {} as Record<string, string> };
  const err = (f: string) => problems[f] ?? server.fields[f];
  const people = [
    { value: 'me', label: t('deals.fields.ownerMe') },
    ...members.filter((m) => m.userId !== me).map((m) => ({ value: m.userId, label: m.displayName })),
  ];

  return (
    <form
      noValidate
      className="grid gap-3 sm:grid-cols-2"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <div className="sm:col-span-2">
        <TextField
          id="deal-title"
          label={t('deals.fields.title')}
          value={title}
          maxLength={TITLE_MAX}
          autoFocus
          onChange={(e) => setTitle(e.target.value)}
          error={err('title')}
        />
      </div>
      <div className="sm:col-span-2">
        {picked ? (
          <Field>
            <FieldLabel htmlFor="deal-contact">{t('deals.fields.contact')}</FieldLabel>
            <div className="flex items-center gap-2">
              <span id="deal-contact" className="truncate rounded-md border bg-muted/40 px-3 py-1.5 text-sm">
                {picked.name}
              </span>
              {contact ? null : (
                <Button
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  aria-label={t('deals.fields.contactChange')}
                  onClick={() => setPicked(null)}
                >
                  <XIcon aria-hidden="true" />
                </Button>
              )}
            </div>
          </Field>
        ) : (
          <Field data-invalid={err('contact') ? true : undefined}>
            <FieldLabel htmlFor="deal-contact-search">{t('deals.fields.contact')}</FieldLabel>
            <input
              id="deal-contact-search"
              type="search"
              value={search}
              placeholder={t('deals.fields.contactSearch')}
              aria-invalid={err('contact') ? true : undefined}
              aria-controls="deal-contact-results"
              onChange={(e) => setSearch(e.target.value)}
              className="h-9 w-full rounded-md border bg-transparent px-3 text-sm outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
            />
            {search.trim() !== '' ? (
              <ul id="deal-contact-results" className="flex max-h-40 flex-col overflow-y-auto rounded-md border">
                {found.items.length === 0 && !found.isFetching ? (
                  <li className="px-3 py-2 text-muted-foreground text-sm">{t('deals.fields.contactNone')}</li>
                ) : (
                  found.items.map((c) => (
                    <li key={c.id}>
                      <button
                        type="button"
                        className="flex w-full flex-col px-3 py-1.5 text-left text-sm hover:bg-muted focus-visible:bg-muted outline-none"
                        onClick={() => setPicked({ id: c.id, name: c.name })}
                      >
                        <span>{c.name}</span>
                        {c.detail ? <span className="text-muted-foreground text-xs">{c.detail}</span> : null}
                      </button>
                    </li>
                  ))
                )}
              </ul>
            ) : null}
            <FieldError>{err('contact')}</FieldError>
          </Field>
        )}
      </div>
      {pipelines.length > 1 ? (
        <SelectField
          id="deal-pipeline"
          label={t('deals.fields.pipeline')}
          value={current?.id ?? ''}
          onValueChange={(v) => {
            setPipeline(v);
            setStage('');
          }}
          options={pipelines.map((p) => ({ value: p.id, label: p.name }))}
        />
      ) : null}
      <SelectField
        id="deal-stage"
        label={t('deals.fields.stage')}
        value={stageId}
        onValueChange={setStage}
        options={openStages.map((s) => ({ value: s.id, label: s.name }))}
        error={err('stage')}
      />
      <Field data-invalid={err('amount') ? true : undefined}>
        <FieldLabel htmlFor="deal-amount">{t('deals.fields.amount')}</FieldLabel>
        <input
          id="deal-amount"
          inputMode="decimal"
          value={amount}
          aria-invalid={err('amount') ? true : undefined}
          aria-describedby="deal-amount-hint"
          onChange={(e) => setAmount(e.target.value)}
          className="h-9 w-full rounded-md border bg-transparent px-3 text-sm tabular-nums outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
        />
        <FieldDescription id="deal-amount-hint">
          {t('deals.fields.amountHint', { currency: current?.currency ?? 'USD' })}
        </FieldDescription>
        <FieldError>{err('amount')}</FieldError>
      </Field>
      <TextField
        id="deal-close-on"
        type="date"
        label={t('deals.fields.closeOn')}
        value={closeOn}
        onChange={(e) => setCloseOn(e.target.value)}
      />
      <SelectField
        id="deal-owner"
        label={t('deals.fields.owner')}
        value={owner}
        onValueChange={setOwner}
        options={people}
        error={err('owner')}
      />
      <Field className="sm:col-span-2" data-invalid={err('notes') ? true : undefined}>
        <FieldLabel htmlFor="deal-notes">{t('deals.fields.notes')}</FieldLabel>
        <Textarea id="deal-notes" value={notes} maxLength={NOTES_MAX} onChange={(e) => setNotes(e.target.value)} />
        <FieldError>{err('notes')}</FieldError>
      </Field>
      <div className="sm:col-span-2">
        <FormError message={server.form} />
      </div>
      <div className="flex justify-end gap-2 sm:col-span-2">
        <Button type="button" variant="outline" onClick={onCancel}>
          {t('deals.create.cancel')}
        </Button>
        <Button type="submit" disabled={create.isPending}>
          {t('deals.create.submit')}
        </Button>
      </div>
    </form>
  );
}
