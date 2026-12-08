import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { Input } from '@omni/ui/components/input';
import type * as React from 'react';

export interface TextFieldProps extends React.ComponentProps<typeof Input> {
  id: string;
  label: string;
  /** Message shown under the input and linked with aria-describedby. */
  error?: string;
  /** Help shown under the input (e.g. the password rule), also linked. */
  hint?: string;
}

/** Labelled input with its help and error associated for screen readers (spec 0003 §9). */
export function TextField({ id, label, error, hint, ...input }: TextFieldProps) {
  const hintId = hint ? `${id}-hint` : undefined;
  const errorId = error ? `${id}-error` : undefined;
  const describedBy = [hintId, errorId].filter(Boolean).join(' ') || undefined;
  return (
    <Field data-invalid={error ? true : undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Input id={id} aria-invalid={error ? true : undefined} aria-describedby={describedBy} {...input} />
      {hint ? <FieldDescription id={hintId}>{hint}</FieldDescription> : null}
      <FieldError id={errorId}>{error}</FieldError>
    </Field>
  );
}
