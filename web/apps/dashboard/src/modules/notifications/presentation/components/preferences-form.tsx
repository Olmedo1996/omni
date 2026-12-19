import { Button } from '@omni/ui/components/button';
import { Checkbox } from '@omni/ui/components/checkbox';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { useTranslation } from 'react-i18next';

import {
  type Media,
  type Preferences,
  REASONS,
  type Reason,
  SOUND_MODES,
  type SoundMode,
} from '../../domain/notification';

const MEDIA = ['inApp', 'email', 'push'] as const satisfies readonly (keyof Media)[];

/**
 * The kinds of notice by medium, and the sound (spec 0030 §9). The page owns the values and
 * saves them; this only draws and reports changes.
 */
export function PreferencesForm({
  value,
  onChange,
  onSubmit,
  onTestSound,
  pending,
  saved,
  error,
}: {
  value: Preferences;
  onChange: (next: Preferences) => void;
  onSubmit: () => void;
  onTestSound: () => void;
  pending: boolean;
  saved: boolean;
  error?: string;
}) {
  const { t } = useTranslation();
  const setMedia = (reason: Reason, medium: keyof Media, on: boolean) =>
    onChange({ ...value, types: { ...value.types, [reason]: { ...value.types[reason], [medium]: on } } });
  const setMode = (mode: SoundMode) => onChange({ ...value, sound: { ...value.sound, mode } });
  return (
    <form
      className="flex flex-col gap-6"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
    >
      <SectionCard title={t('notifications.settings.types')}>
        <p className="text-sm text-muted-foreground">{t('notifications.settings.typesHint')}</p>
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-muted-foreground">
              <th scope="col" className="py-2 font-medium">
                {t('notifications.settings.type')}
              </th>
              {MEDIA.map((m) => (
                <th key={m} scope="col" className="w-20 py-2 text-center font-medium">
                  {t(`notifications.settings.${m}`)}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {REASONS.map((r) => (
              <tr key={r} className="border-t">
                <th scope="row" className="py-2 text-left font-normal">
                  {t(`notifications.settings.reasons.${r}`)}
                </th>
                {MEDIA.map((m) => (
                  <td key={m} className="py-2 text-center">
                    <Checkbox
                      checked={value.types[r][m]}
                      onCheckedChange={(on) => setMedia(r, m, on === true)}
                      aria-label={t('notifications.settings.medium', {
                        type: t(`notifications.settings.reasons.${r}`),
                        medium: t(`notifications.settings.${m}`),
                      })}
                    />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </SectionCard>
      <SectionCard title={t('notifications.settings.sound.title')}>
        <fieldset className="flex flex-col gap-2">
          <legend className="mb-1 text-sm font-medium">{t('notifications.settings.sound.mode')}</legend>
          {SOUND_MODES.map((m) => (
            <label key={m} className="flex items-center gap-2 text-sm">
              <input
                type="radio"
                name="sound-mode"
                value={m}
                checked={value.sound.mode === m}
                onChange={() => setMode(m)}
                className="size-4 accent-primary"
              />
              {t(`notifications.settings.sound.${m}`)}
            </label>
          ))}
        </fieldset>
        <CheckboxField
          id="sound-always"
          label={t('notifications.settings.sound.always')}
          checked={value.sound.always}
          disabled={value.sound.mode === 'off'}
          onCheckedChange={(on) => onChange({ ...value, sound: { ...value.sound, always: on } })}
        />
        <div>
          <Button type="button" variant="outline" size="sm" onClick={onTestSound}>
            {t('notifications.settings.sound.test')}
          </Button>
        </div>
      </SectionCard>
      <div className="flex items-center gap-3">
        <Button type="submit" disabled={pending}>
          {pending ? t('notifications.settings.saving') : t('notifications.settings.save')}
        </Button>
        {saved ? <FormStatus>{t('notifications.settings.saved')}</FormStatus> : null}
      </div>
      <FormError message={error} />
    </form>
  );
}
