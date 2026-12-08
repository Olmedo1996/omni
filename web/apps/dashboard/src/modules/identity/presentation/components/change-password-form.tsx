import { TextField } from '@omni/ui/components/text-field';
import type { UseFormReturn } from 'react-hook-form';

import { useTranslateMessage } from '@/shared/i18n/message';

export interface ChangePasswordValues {
  current: string;
  next: string;
}

export interface ChangePasswordFormProps {
  form: UseFormReturn<ChangePasswordValues>;
  onSubmit: (values: ChangePasswordValues) => void;
  passwordHint: string;
  pending: boolean;
  done: boolean;
  error?: string;
}

export function ChangePasswordForm({ form, onSubmit, passwordHint, pending, done, error }: ChangePasswordFormProps) {
  const translate = useTranslateMessage();
  const { errors } = form.formState;
  return (
    <section aria-labelledby="password-title">
      <h2 id="password-title">Cambiar contraseña</h2>
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <TextField
          id="password-current"
          label="Contraseña actual"
          type="password"
          autoComplete="current-password"
          error={translate(errors.current?.message)}
          {...form.register('current')}
        />
        <TextField
          id="password-next"
          label="Contraseña nueva"
          type="password"
          autoComplete="new-password"
          hint={passwordHint}
          error={translate(errors.next?.message)}
          {...form.register('next')}
        />
        {done ? <p role="status">Contraseña cambiada. Hemos cerrado tus otras sesiones.</p> : null}
        {error ? <p role="alert">{error}</p> : null}
        <button type="submit" disabled={pending}>
          {pending ? 'Cambiando…' : 'Cambiar contraseña'}
        </button>
      </form>
    </section>
  );
}
