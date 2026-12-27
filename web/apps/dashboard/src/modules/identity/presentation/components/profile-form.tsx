import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { type UseFormReturn, useWatch } from 'react-hook-form';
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
  const locale = useWatch({ control: form.control, name: 'locale' });
  const timeZone = useWatch({ control: form.control, name: 'timeZone' });
  return (
    <SectionCard title={t('identity.profile.title')}>
      <form noValidate onSubmit={form.handleSubmit(onSubmit)}>
        <FieldGroup grid>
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
            value={locale}
            onValueChange={(v) => form.setValue('locale', v as ProfileValues['locale'], { shouldDirty: true })}
            options={LOCALES.map((locale) => ({ value: locale, label: t(`common.languages.${locale}`) }))}
          />
          <SelectField
            id="profile-tz"
            label={t('identity.profile.timeZone')}
            error={translate(errors.timeZone?.message)}
            value={timeZone}
            onValueChange={(v) => form.setValue('timeZone', v, { shouldDirty: true })}
            options={timeZones.map((tz) => ({ value: tz, label: tz }))}
          />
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
