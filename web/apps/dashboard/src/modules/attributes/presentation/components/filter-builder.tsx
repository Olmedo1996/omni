import { Button } from '@omni/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { FormError } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@omni/ui/components/select';
import { ChevronDownIcon, PlusIcon, XIcon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  type Condition,
  type FieldInfo,
  type Filter,
  isComplete,
  MAX_CONDITIONS,
  MAX_VALUES,
  type Op,
  opsFor,
  valueCount,
} from '../../domain/filter';
import { type Choice, type Choices, fieldLabel, opLabel, valueChoices } from '../view-models/filter-labels';

/**
 * Builds the conditions of a filter (spec 0038 §4): a field, an operator that fits it and its
 * values; conditions all hold, the values of one are alternatives. Props only.
 */
export function FilterBuilder({
  fields,
  choices,
  initial,
  onApply,
  onCancel,
}: {
  fields: FieldInfo[];
  choices: Choices;
  initial: Filter | null;
  onApply: (filter: Filter | null) => void;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const [rows, setRows] = useState<Condition[]>(
    () => initial?.conditions.map((c) => ({ ...c, values: [...c.values] })) ?? [],
  );
  const [checked, setChecked] = useState(false);
  const info = (field: string) => fields.find((f) => f.field === field);
  const incomplete = rows.some((r) => {
    const f = info(r.field);
    return !f || !isComplete(r, f.kind);
  });

  const add = () => {
    const first = fields[0];
    if (!first) return;
    setRows((list) => [...list, blank(first)]);
  };
  const change = (i: number, next: Condition) => setRows((list) => list.map((r, j) => (j === i ? next : r)));

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setChecked(true);
    if (incomplete) return;
    onApply(rows.length > 0 ? { conditions: rows } : null);
  };

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-4">
      {checked && incomplete ? <FormError>{t('attributes.filter.incomplete')}</FormError> : null}
      <ol className="flex flex-col gap-3">
        {rows.map((r, i) => {
          const f = info(r.field) ?? fields[0];
          if (!f) return null;
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: a condition has no id; its place is its identity.
            <li key={i} className="flex flex-col gap-2 rounded-lg border p-3">
              <div className="flex items-center gap-2">
                <Select value={f.field} onValueChange={(v) => change(i, blank(info(v) ?? f))}>
                  <SelectTrigger aria-label={t('attributes.filter.field')} className="min-w-0 flex-1">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent position="popper">
                    {fields.map((x) => (
                      <SelectItem key={x.field} value={x.field}>
                        {fieldLabel(t, x)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <Button
                  type="button"
                  size="icon"
                  variant="ghost"
                  aria-label={t('attributes.filter.remove', { n: i + 1 })}
                  onClick={() => setRows((list) => list.filter((_, j) => j !== i))}
                >
                  <XIcon aria-hidden="true" />
                </Button>
              </div>
              <Select
                value={r.op}
                onValueChange={(v) => change(i, { ...r, op: v as Op, values: emptyValues(v as Op) })}
              >
                <SelectTrigger aria-label={t('attributes.filter.op')} className="w-full">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent position="popper">
                  {opsFor(f.kind).map((op) => (
                    <SelectItem key={op} value={op}>
                      {opLabel(t, f.kind, op)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Values
                info={f}
                condition={r}
                choices={valueChoices(t, f, choices)}
                onChange={(values) => change(i, { ...r, values })}
              />
            </li>
          );
        })}
      </ol>
      <Button
        type="button"
        variant="outline"
        size="sm"
        className="self-start"
        disabled={rows.length >= MAX_CONDITIONS || fields.length === 0}
        onClick={add}
      >
        <PlusIcon aria-hidden="true" />
        {t('attributes.filter.add')}
      </Button>
      {rows.length >= MAX_CONDITIONS ? (
        <p className="text-xs text-muted-foreground">{t('attributes.filter.tooMany')}</p>
      ) : null}
      <div className="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="outline" onClick={onCancel}>
          {t('attributes.filter.cancel')}
        </Button>
        <Button type="submit">{t('attributes.filter.apply')}</Button>
      </div>
    </form>
  );
}

function blank(f: FieldInfo): Condition {
  const op = opsFor(f.kind)[0] ?? 'is';
  return { field: f.field, op, values: emptyValues(op) };
}

function emptyValues(op: Op): string[] {
  const n = valueCount(op);
  return n === 0 ? [] : n === 2 ? ['', ''] : n === 1 ? [''] : [];
}

/** The control of the values: checkboxes for fixed choices, dates, a number of days or text. */
function Values({
  info,
  condition,
  choices,
  onChange,
}: {
  info: FieldInfo;
  condition: Condition;
  choices: Choice[] | null;
  onChange: (values: string[]) => void;
}) {
  const { t } = useTranslation();
  const n = valueCount(condition.op);
  if (n === 0) return null;
  const date = info.kind === 'time' || info.kind === 'date';
  const days = condition.op === 'before_days' || condition.op === 'within_days';

  if (choices && n === 'many') {
    const single = info.kind === 'bool' || info.kind === 'checkbox';
    if (single) {
      return (
        <Select value={condition.values[0] ?? ''} onValueChange={(v) => onChange([v])}>
          <SelectTrigger aria-label={t('attributes.filter.value')} className="w-full">
            <SelectValue placeholder={t('attributes.section.pick')} />
          </SelectTrigger>
          <SelectContent position="popper">
            {choices.map((c) => (
              <SelectItem key={c.value} value={c.value}>
                {c.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      );
    }
    const picked = condition.values;
    const summary = picked.map((v) => choices.find((c) => c.value === v)?.label ?? v).join(t('attributes.filter.or'));
    return (
      <DropdownMenu modal={false}>
        <DropdownMenuTrigger asChild>
          <Button
            type="button"
            variant="outline"
            className="w-full justify-between font-normal"
            aria-label={t('attributes.filter.value')}
          >
            <span className="truncate">{summary || t('attributes.section.pick')}</span>
            <ChevronDownIcon aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="max-h-72 overflow-y-auto">
          {choices.map((c) => (
            <DropdownMenuCheckboxItem
              key={c.value}
              checked={picked.includes(c.value)}
              disabled={!picked.includes(c.value) && picked.length >= MAX_VALUES}
              onSelect={(e) => e.preventDefault()}
              onCheckedChange={(on) => onChange(on ? [...picked, c.value] : picked.filter((v) => v !== c.value))}
            >
              {c.label}
            </DropdownMenuCheckboxItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>
    );
  }

  if (info.kind === 'tag' || ((info.kind === 'channel' || info.kind === 'inbox') && !choices)) {
    return (
      <div className="flex flex-col gap-1">
        <Input
          aria-label={t('attributes.filter.value')}
          value={condition.values.join(', ')}
          onChange={(e) =>
            onChange(
              e.target.value
                .split(',')
                .map((s) => s.trim())
                .filter(Boolean)
                .slice(0, MAX_VALUES),
            )
          }
        />
        <p className="text-xs text-muted-foreground">{t('attributes.filter.tagsHint')}</p>
      </div>
    );
  }

  const count = n === 'many' ? 1 : n;
  const labels =
    count === 2 ? [t('attributes.filter.from'), t('attributes.filter.to')] : [t('attributes.filter.value')];
  const values = Array.from({ length: count }, (_, i) => condition.values[i] ?? '');
  return (
    <div className="flex gap-2">
      {values.map((v, i) => (
        <Input
          // biome-ignore lint/suspicious/noArrayIndexKey: from and to.
          key={i}
          aria-label={days ? t('attributes.filter.days') : labels[i]}
          type={days ? 'number' : date ? 'date' : 'text'}
          inputMode={days || info.kind === 'number' ? 'decimal' : undefined}
          min={days ? 0 : undefined}
          value={v}
          onChange={(e) => {
            const next = [...values];
            next[i] = e.target.value;
            onChange(next);
          }}
        />
      ))}
    </div>
  );
}
