import { Field, FieldError, FieldLabel } from '@omni/ui/components/field';
import { NativeSelect } from '@omni/ui/components/native-select';
import type * as React from 'react';

export interface SelectFieldProps extends React.ComponentProps<typeof NativeSelect> {
  id: string;
  label: string;
  /** Message shown under the select and linked with aria-describedby. */
  error?: string;
}

/** Labelled native select, associated like TextField. `children` are the options. */
export function SelectField({ id, label, error, ...select }: SelectFieldProps) {
  const errorId = error ? `${id}-error` : undefined;
  return (
    <Field data-invalid={error ? true : undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <NativeSelect id={id} aria-invalid={error ? true : undefined} aria-describedby={errorId} {...select} />
      <FieldError id={errorId}>{error}</FieldError>
    </Field>
  );
}
