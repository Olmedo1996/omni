import { TextField } from '@omni/ui/components/text-field';
import type { UseFormReturn } from 'react-hook-form';

import { useTranslateMessage } from '@/shared/i18n/message';

export interface ProfileValues {
  displayName: string;
  locale: 'es' | 'en';
  timeZone: string;
}

export interface ProfileFormProps {
  form: UseFormReturn<ProfileValues>;
  onSubmit: (values: ProfileValues) => void;
  timeZones: string[];
  email: string;
  pending: boolean;
  saved: boolean;
  error?: string;
}

export function ProfileForm({ form, onSubmit, timeZones, email, pending, saved, error }: ProfileFormProps) {
  const translate = useTranslateMessage();
  const { errors } = form.formState;
  return (
    <section aria-labelledby="profile-title">
      <h2 id="profile-title">Perfil</h2>
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <p>Email: {email}</p>
        <TextField
          id="profile-name"
          label="Nombre"
          autoComplete="name"
          error={translate(errors.displayName?.message)}
          {...form.register('displayName')}
        />
        <div>
          <label htmlFor="profile-locale">Idioma</label>
          <select id="profile-locale" {...form.register('locale')}>
            <option value="es">Español</option>
            <option value="en">English</option>
          </select>
        </div>
        <div>
          <label htmlFor="profile-tz">Zona horaria</label>
          <select
            id="profile-tz"
            aria-invalid={errors.timeZone ? true : undefined}
            aria-describedby={errors.timeZone ? 'profile-tz-error' : undefined}
            {...form.register('timeZone')}
          >
            {timeZones.map((tz) => (
              <option key={tz} value={tz}>
                {tz}
              </option>
            ))}
          </select>
          {errors.timeZone ? (
            <p id="profile-tz-error" role="alert">
              {translate(errors.timeZone.message)}
            </p>
          ) : null}
        </div>
        {saved ? <p role="status">Guardado.</p> : null}
        {error ? <p role="alert">{error}</p> : null}
        <button type="submit" disabled={pending}>
          {pending ? 'Guardando…' : 'Guardar perfil'}
        </button>
      </form>
    </section>
  );
}
