import { Button } from '@omni/ui/components/button';
import { FieldGroup, FieldSet } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { NativeSelectOption } from '@omni/ui/components/native-select';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import type { FormEvent } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';
import { LOCALES } from '@/shared/preferences/locale';

import type { SettingsChanges, TenantSettings } from '../../domain/tenant';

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
  /** Field name → message key. */
  fieldErrors: Record<string, string>;
  onSubmit: (changes: SettingsChanges) => void;
  onReload: () => void;
}

export function GeneralSettingsForm(props: GeneralSettingsFormProps) {
  const { settings, canEdit, timeZones, pending, saved, error, conflict, fieldErrors, onSubmit, onReload } = props;
  const { t } = useTranslation();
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
    <form key={settings.version} noValidate onSubmit={submit} aria-label={t('tenancy.settings.title')}>
      <FieldGroup>
        <FieldSet disabled={!canEdit || pending}>
          <TextField
            id="settings-name"
            name="name"
            label={t('tenancy.settings.name')}
            defaultValue={settings.name}
            maxLength={LIMITS.nameMax}
            error={translate(fieldErrors.name)}
          />
          <SelectField
            id="settings-locale"
            name="default_locale"
            label={t('common.language')}
            defaultValue={settings.defaultLocale}
            error={translate(fieldErrors.default_locale)}
          >
            {LOCALES.map((locale) => (
              <NativeSelectOption key={locale} value={locale}>
                {t(`common.languages.${locale}`)}
              </NativeSelectOption>
            ))}
          </SelectField>
          <SelectField
            id="settings-tz"
            name="time_zone"
            label={t('tenancy.settings.timeZone')}
            defaultValue={settings.timeZone}
            error={translate(fieldErrors.time_zone)}
          >
            {zones.map((z) => (
              <NativeSelectOption key={z} value={z}>
                {z}
              </NativeSelectOption>
            ))}
          </SelectField>
        </FieldSet>
        {saved ? <FormStatus>{t('tenancy.settings.saved')}</FormStatus> : null}
        <FormError message={translate(error)}>
          {conflict ? (
            <Button type="button" variant="outline" onClick={onReload}>
              {t('tenancy.settings.reload')}
            </Button>
          ) : null}
        </FormError>
        {canEdit ? (
          <Button type="submit" disabled={pending}>
            {pending ? t('tenancy.settings.saving') : t('tenancy.settings.save')}
          </Button>
        ) : (
          <p className="text-muted-foreground">{t('tenancy.settings.adminOnly')}</p>
        )}
      </FieldGroup>
    </form>
  );
}
