import { Field, FieldDescription, FieldLabel } from '@omni/ui/components/field';
import { Input } from '@omni/ui/components/input';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@omni/ui/components/select';
import { Textarea } from '@omni/ui/components/textarea';
import { useState } from 'react';

import { splitMinutes, UNIT_MINUTES, type Unit } from '../../domain/flow';

/** A labelled textarea with an optional hint and a character limit. */
export function TextAreaField({
  id,
  label,
  hint,
  value,
  maxLength,
  invalid,
  onChange,
}: {
  id: string;
  label: string;
  hint?: string;
  value: string;
  maxLength: number;
  invalid?: boolean;
  onChange: (v: string) => void;
}) {
  const hintId = hint ? `${id}-hint` : undefined;
  return (
    <Field data-invalid={invalid ? true : undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Textarea
        id={id}
        value={value}
        maxLength={maxLength}
        rows={3}
        aria-invalid={invalid ? true : undefined}
        aria-describedby={hintId}
        onChange={(e) => onChange(e.target.value)}
      />
      {hint ? <FieldDescription id={hintId}>{hint}</FieldDescription> : null}
    </Field>
  );
}

/** A number of minutes, written as a value and a unit (minutes, hours or days). */
export function DurationField({
  id,
  label,
  hint,
  minutes,
  units,
  unitLabel,
  onChange,
}: {
  id: string;
  label: string;
  hint?: string;
  minutes: number;
  units: Record<Unit, string>;
  unitLabel: string;
  onChange: (minutes: number) => void;
}) {
  const start = splitMinutes(minutes);
  const [unit, setUnit] = useState<Unit>(start.unit);
  const value = minutes === 0 ? 0 : Math.round((minutes / UNIT_MINUTES[unit]) * 100) / 100;
  const hintId = hint ? `${id}-hint` : undefined;
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <div className="flex gap-2">
        <Input
          id={id}
          type="number"
          min={0}
          className="w-24"
          value={String(value)}
          aria-describedby={hintId}
          onChange={(e) => {
            const n = Number(e.target.value);
            if (Number.isFinite(n) && n >= 0) onChange(Math.round(n * UNIT_MINUTES[unit]));
          }}
        />
        <Select
          value={unit}
          onValueChange={(u) => {
            const next = u as Unit;
            setUnit(next);
            onChange(Math.round(value * UNIT_MINUTES[next]));
          }}
        >
          <SelectTrigger className="w-32" aria-label={unitLabel}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent position="popper">
            {(Object.keys(UNIT_MINUTES) as Unit[]).map((u) => (
              <SelectItem key={u} value={u}>
                {units[u]}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {hint ? <FieldDescription id={hintId}>{hint}</FieldDescription> : null}
    </Field>
  );
}
