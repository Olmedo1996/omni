import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { FilterIcon, XIcon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';

import { encodeFilter, type Filter, fieldsOf, type ListType, sameFilter, without } from '../../domain/filter';
import { type SavedView, VIEW_NAME_MAX } from '../../domain/view';
import { FilterBuilder } from '../components/filter-builder';
import { useListFilter } from '../hooks/list-filter';
import { useCreateView, useUpdateView } from '../hooks/mutations';
import { useDefinitions, useViews } from '../hooks/queries';
import { type Choices, conditionLabel } from '../view-models/filter-labels';
import { errorMessage } from '../view-models/messages';

loadLazyTexts();

/** What a list keeps in its address: the filter as JSON and the saved view it came from. */
export interface ListAddress {
  filter?: string;
  view?: string;
}

/**
 * «Filter» next to the tabs of a list, the chips of the conditions applied and «Save view»
 * (spec 0038 §9). The host keeps the filter in the address, sends it to the list as it is (the
 * server leaves out conditions on deleted attributes) and passes it back here.
 */
export function ListFilterBar({
  type,
  address,
  choices,
  onChange,
}: {
  type: ListType;
  address: ListAddress;
  choices: Choices;
  /** The filter or the view changed: the host puts this in the address. */
  onChange: (next: ListAddress) => void;
}) {
  const { t } = useTranslation();
  const { filter, dropped } = useListFilter(type, address.filter);
  const view = useViews(type).data?.find((v) => v.id === address.view) ?? null;
  const set = (f: Filter | null) => onChange({ filter: encodeFilter(f), view: f ? address.view : undefined });
  const onViewSaved = (v: SavedView) => onChange({ filter: encodeFilter(v.filter), view: v.id });
  const [building, setBuilding] = useState(false);
  const [saving, setSaving] = useState(false);
  const own = useDefinitions(type);
  const contact = useDefinitions('contact', type === 'conversation');
  const fields = fieldsOf(type, own.data ?? [], type === 'conversation' ? (contact.data ?? []) : []);
  const update = useUpdateView();
  const translate = useTranslateMessage();
  const conditions = filter?.conditions ?? [];
  const changed = view !== null && !sameFilter(view.filter, filter);

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center gap-2">
        <Button type="button" size="sm" variant="outline" onClick={() => setBuilding(true)}>
          <FilterIcon aria-hidden="true" />
          {conditions.length > 0
            ? t('attributes.filter.buttonCount', { count: conditions.length })
            : t('attributes.filter.button')}
        </Button>
        {conditions.length > 0 && (view === null || changed) ? (
          <Button type="button" size="sm" variant="ghost" onClick={() => setSaving(true)}>
            {view === null ? t('attributes.views.save') : t('attributes.views.saveAsNew')}
          </Button>
        ) : null}
        {changed && view && filter ? (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={update.isPending}
            onClick={() => update.mutate({ id: view.id, filter }, { onSuccess: onViewSaved })}
          >
            {t('attributes.views.update')}
          </Button>
        ) : null}
        {conditions.length > 0 ? (
          <Button type="button" size="sm" variant="ghost" onClick={() => set(null)}>
            {t('attributes.filter.clear')}
          </Button>
        ) : null}
      </div>
      {conditions.length > 0 ? (
        <ul aria-label={t('attributes.filter.chips')} className="flex flex-wrap gap-1">
          {conditions.map((c, i) => {
            const info = fields.find((f) => f.field === c.field);
            const label = info ? conditionLabel(t, info, c, choices) : c.field;
            return (
              <li
                // biome-ignore lint/suspicious/noArrayIndexKey: a condition has no id; its place is its identity.
                key={i}
                className="flex items-center gap-1 rounded-full border bg-muted/50 py-0.5 pr-1 pl-2.5 text-xs"
              >
                <span className="max-w-64 truncate">{label}</span>
                <button
                  type="button"
                  className="rounded-full p-0.5 hover:bg-muted"
                  aria-label={t('attributes.filter.removeChip', { label })}
                  onClick={() => filter && set(without(filter, i))}
                >
                  <XIcon className="size-3" aria-hidden="true" />
                </button>
              </li>
            );
          })}
        </ul>
      ) : null}
      {dropped > 0 ? <p className="text-xs text-muted-foreground">{t('attributes.filter.dropped')}</p> : null}
      {update.error ? (
        <p role="alert" className="text-xs text-destructive">
          {translate(errorMessage(update.error))}
        </p>
      ) : null}
      <Dialog open={building} onOpenChange={setBuilding}>
        <DialogContent closeLabel={t('attributes.filter.cancel')} className="max-h-[90vh] overflow-y-auto">
          <DialogTitle>{t('attributes.filter.title')}</DialogTitle>
          <DialogDescription>{t('attributes.filter.description')}</DialogDescription>
          {building ? (
            <FilterBuilder
              fields={fields}
              choices={choices}
              initial={filter}
              onCancel={() => setBuilding(false)}
              onApply={(next) => {
                setBuilding(false);
                set(next);
              }}
            />
          ) : null}
        </DialogContent>
      </Dialog>
      <Dialog open={saving} onOpenChange={setSaving}>
        <DialogContent closeLabel={t('attributes.views.cancel')}>
          <DialogTitle>{t('attributes.views.saveTitle')}</DialogTitle>
          <DialogDescription>{t('attributes.views.saveDescription')}</DialogDescription>
          {saving && filter ? (
            <SaveViewForm
              type={type}
              filter={filter}
              onCancel={() => setSaving(false)}
              onSaved={(v) => {
                setSaving(false);
                onViewSaved(v);
              }}
            />
          ) : null}
        </DialogContent>
      </Dialog>
    </div>
  );
}

function SaveViewForm({
  type,
  filter,
  onCancel,
  onSaved,
}: {
  type: ListType;
  filter: Filter;
  onCancel: () => void;
  onSaved: (view: SavedView) => void;
}) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const admin = useActiveTenant().data?.role === 'admin';
  const [name, setName] = useState('');
  const [shared, setShared] = useState(false);
  const [checked, setChecked] = useState(false);
  const create = useCreateView();
  const missing = name.trim() === '';

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setChecked(true);
    if (missing) return;
    create.mutate({ type, name: name.trim(), filter, shared: admin && shared }, { onSuccess: onSaved });
  };

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4">
      {create.error ? <FormError>{translate(errorMessage(create.error))}</FormError> : null}
      <TextField
        id="view-name"
        label={t('attributes.views.name')}
        value={name}
        maxLength={VIEW_NAME_MAX}
        error={checked && missing ? t('common.fieldErrors.required') : undefined}
        onChange={(e) => setName(e.target.value)}
      />
      {admin ? (
        <div className="flex flex-col gap-1">
          <CheckboxField
            id="view-shared"
            label={t('attributes.views.share')}
            checked={shared}
            onCheckedChange={setShared}
          />
          <p className="text-xs text-muted-foreground">{t('attributes.views.shareHint')}</p>
        </div>
      ) : null}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={onCancel}>
          {t('attributes.views.cancel')}
        </Button>
        <Button type="submit" disabled={create.isPending}>
          {create.isPending ? t('attributes.views.creating') : t('attributes.views.create')}
        </Button>
      </div>
    </form>
  );
}
