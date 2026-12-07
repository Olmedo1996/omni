import type { FormEvent } from 'react';

import { Field } from './field';

export interface CreateTenantFormProps {
  pending: boolean;
  error?: string;
  fieldErrors: Record<string, string>;
  onSubmit: (name: string) => void;
}

export function CreateTenantForm({ pending, error, fieldErrors, onSubmit }: CreateTenantFormProps) {
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    onSubmit(String(new FormData(e.currentTarget).get('name') ?? ''));
  };
  return (
    <form noValidate onSubmit={submit} aria-label="Crear empresa">
      <Field
        id="tenant-name"
        name="name"
        label="Nombre de la empresa"
        required
        maxLength={100}
        error={fieldErrors.name}
      />
      {error ? <p role="alert">{error}</p> : null}
      <button type="submit" disabled={pending}>
        {pending ? 'Creando…' : 'Crear empresa'}
      </button>
    </form>
  );
}
