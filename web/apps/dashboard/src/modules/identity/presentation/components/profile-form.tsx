import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { NativeSelectOption } from '@omni/ui/components/native-select';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import type { UseFormReturn } from 'react-hook-form';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';
import { LOCALES } from '@/shared/preferences/locale';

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
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const { errors, isDirty } = form.formState;
  return (
    <SectionCard title={t('identity.profile.title')}>
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <FieldGroup>
          <p className="break-all text-muted-foreground">{t('identity.profile.email', { email })}</p>
          <TextField
            id="profile-name"
            label={t('identity.fields.name')}
            autoComplete="name"
            error={translate(errors.displayName?.message)}
            {...form.register('displayName')}
          />
          <SelectField
            id="profile-locale"
            label={t('common.language')}
            error={translate(errors.locale?.message)}
            {...form.register('locale')}
          >
            {LOCALES.map((locale) => (
              <NativeSelectOption key={locale} value={locale}>
                {t(`common.languages.${locale}`)}
              </NativeSelectOption>
            ))}
          </SelectField>
          <SelectField
            id="profile-tz"
            label={t('identity.profile.timeZone')}
            error={translate(errors.timeZone?.message)}
            {...form.register('timeZone')}
          >
            {timeZones.map((tz) => (
              <NativeSelectOption key={tz} value={tz}>
                {tz}
              </NativeSelectOption>
            ))}
          </SelectField>
          {saved ? <FormStatus>{t('identity.profile.saved')}</FormStatus> : null}
          <FormError message={error} />
          <Button type="submit" disabled={pending || !isDirty}>
            {pending ? t('identity.profile.saving') : t('identity.profile.save')}
          </Button>
        </FieldGroup>
      </form>
    </SectionCard>
  );
}
