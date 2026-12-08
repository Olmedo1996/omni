import { TextField } from '@omni/ui/components/text-field';
import type { FormEvent } from 'react';
import { type Message, useTranslateMessage } from '@/shared/i18n/message';
import type { Locale, SettingsChanges, TenantSettings } from '../../domain/tenant';

export interface GeneralSettingsFormProps {
  settings: TenantSettings;
  /** Only admins edit; the rest see the values. */
  canEdit: boolean;
  timeZones: string[];
  pending: boolean;
  saved: boolean;
  error?: Message;
  /** Someone else saved in between: offer to reload. */
  conflict: boolean;
  fieldErrors: Record<string, string>;
  onSubmit: (changes: SettingsChanges) => void;
  onReload: () => void;
}

export function GeneralSettingsForm(props: GeneralSettingsFormProps) {
  const { settings, canEdit, timeZones, pending, saved, error, conflict, fieldErrors, onSubmit, onReload } = props;
  const translate = useTranslateMessage();
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    onSubmit({
      name: String(f.get('name') ?? ''),
      defaultLocale: f.get('default_locale') === 'en' ? 'en' : 'es',
      timeZone: String(f.get('time_zone') ?? ''),
    });
  };
  const zones = timeZones.includes(settings.timeZone) ? timeZones : [settings.timeZone, ...timeZones];
  return (
    // key: a reload shows the new values in the uncontrolled inputs.
    <form key={settings.version} noValidate onSubmit={submit} aria-label="Ajustes generales">
      <fieldset disabled={!canEdit || pending}>
        <TextField
          id="settings-name"
          name="name"
          label="Nombre"
          defaultValue={settings.name}
          maxLength={100}
          error={translate(fieldErrors.name)}
        />
        <div>
          <label htmlFor="settings-locale">Idioma</label>
          <select id="settings-locale" name="default_locale" defaultValue={settings.defaultLocale satisfies Locale}>
            <option value="es">Español</option>
            <option value="en">English</option>
          </select>
        </div>
        <div>
          <label htmlFor="settings-tz">Zona horaria</label>
          <select id="settings-tz" name="time_zone" defaultValue={settings.timeZone}>
            {zones.map((z) => (
              <option key={z} value={z}>
                {z}
              </option>
            ))}
          </select>
          {fieldErrors.time_zone ? <p role="alert">{translate(fieldErrors.time_zone)}</p> : null}
        </div>
      </fieldset>
      {canEdit ? (
        <button type="submit" disabled={pending}>
          {pending ? 'Guardando…' : 'Guardar'}
        </button>
      ) : (
        <p>Solo un administrador puede cambiar estos ajustes.</p>
      )}
      {saved ? <p role="status">Guardado.</p> : null}
      {error ? <p role="alert">{translate(error)}</p> : null}
      {conflict ? (
        <button type="button" onClick={onReload}>
          Recargar
        </button>
      ) : null}
    </form>
  );
}
