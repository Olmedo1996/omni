import { Avatar, AvatarFallback } from '@omni/ui/components/avatar';
import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { type CSSProperties, type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import {
  type Appearance,
  DEFAULT_APPEARANCE,
  FONT_SIZES,
  isFontSize,
  isHexColor,
  isRadius,
  RADII,
  textOnPrimary,
  themeVars,
} from '../../domain/appearance';

// A few soft colours to start from; any other can be typed.
const SWATCHES = ['#6e62cd', '#3b6fd4', '#0f8a7e', '#2f8a4c', '#c2416b', '#b45309'] as const;

type Look = Omit<Appearance, 'version'>;

export interface AppearanceFormProps {
  appearance: Appearance;
  /** The panel is in the dark theme: the preview shows that one. */
  dark: boolean;
  pending: boolean;
  saved: boolean;
  error?: Message;
  conflict: boolean;
  onSubmit: (look: Look) => void;
  onReload: () => void;
}

/** The company's look with a live preview (spec 0057 §4); nothing changes until it is saved. */
export function AppearanceForm(props: AppearanceFormProps) {
  const { appearance, dark, pending, saved, error, conflict, onSubmit, onReload } = props;
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [look, setLook] = useState<Look>({
    primaryColor: appearance.primaryColor,
    radius: appearance.radius,
    fontSize: appearance.fontSize,
  });
  const [hex, setHex] = useState(appearance.primaryColor ?? '');
  const typed = hex.trim();
  const hexInvalid = typed !== '' && !isHexColor(typed);
  const pick = (color: string | null) => {
    setHex(color ?? '');
    setLook((l) => ({ ...l, primaryColor: color }));
  };
  const vars = themeVars(look);
  const previewStyle = { ...(dark ? { ...vars.light, ...vars.dark } : vars.light) } as CSSProperties;
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (hexInvalid) return;
    onSubmit({ ...look, primaryColor: typed === '' ? null : typed.toLowerCase() });
  };
  return (
    <form noValidate onSubmit={submit} aria-label={t('appearance.title')} className="flex flex-col gap-4">
      <SectionCard title={t('appearance.color.title')} description={t('appearance.color.help')}>
        <FieldGroup>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => pick(null)}
              aria-pressed={look.primaryColor === null}
              className="rounded-md border px-2.5 py-1 text-sm aria-pressed:border-primary aria-pressed:bg-accent aria-pressed:text-accent-foreground"
            >
              {t('appearance.color.omni')}
            </button>
            {SWATCHES.map((c) => (
              <button
                key={c}
                type="button"
                onClick={() => pick(c)}
                aria-pressed={look.primaryColor === c}
                aria-label={t('appearance.color.swatch', { color: c })}
                className="size-8 rounded-full border-2 border-transparent ring-offset-2 ring-offset-background aria-pressed:ring-2 aria-pressed:ring-ring"
                style={{ backgroundColor: c }}
              />
            ))}
            <input
              type="color"
              aria-label={t('appearance.color.label')}
              value={look.primaryColor ?? '#6e62cd'}
              onChange={(e) => pick(e.target.value)}
              className="size-8 cursor-pointer rounded-md border bg-transparent p-0.5"
            />
          </div>
          <TextField
            id="appearance-hex"
            label={t('appearance.color.hex')}
            value={hex}
            maxLength={7}
            placeholder={SWATCHES[0]}
            hint={t('appearance.color.hexHint')}
            error={hexInvalid ? t('appearance.color.invalid') : undefined}
            onChange={(e) => {
              setHex(e.target.value);
              const v = e.target.value.trim();
              if (v === '') setLook((l) => ({ ...l, primaryColor: null }));
              else if (isHexColor(v)) setLook((l) => ({ ...l, primaryColor: v.toLowerCase() }));
            }}
          />
          {look.primaryColor && textOnPrimary(look.primaryColor) === 'dark' ? (
            <p className="text-muted-foreground">{t('appearance.color.darkText')}</p>
          ) : null}
        </FieldGroup>
      </SectionCard>

      <SectionCard title={t('appearance.shape.title')} description={t('appearance.shape.help')}>
        <FieldGroup>
          <SelectField
            id="appearance-radius"
            label={t('appearance.shape.radius')}
            value={look.radius}
            onValueChange={(v) => isRadius(v) && setLook((l) => ({ ...l, radius: v }))}
            options={RADII.map((r) => ({ value: r, label: t(`appearance.shape.radii.${r}`) }))}
          />
          <SelectField
            id="appearance-size"
            label={t('appearance.shape.fontSize')}
            value={look.fontSize}
            onValueChange={(v) => isFontSize(v) && setLook((l) => ({ ...l, fontSize: v }))}
            options={FONT_SIZES.map((s) => ({ value: s, label: t(`appearance.shape.sizes.${s}`) }))}
          />
        </FieldGroup>
      </SectionCard>

      <SectionCard title={t('appearance.preview.title')} description={t('appearance.preview.help')}>
        <fieldset
          aria-label={t('appearance.preview.title')}
          style={previewStyle}
          className="m-0 flex min-w-0 flex-col gap-3 rounded-lg border bg-canvas p-4"
        >
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" tabIndex={-1}>
              {t('appearance.preview.primary')}
            </Button>
            <Button type="button" variant="secondary" tabIndex={-1}>
              {t('appearance.preview.secondary')}
            </Button>
            <Badge>{t('appearance.preview.badge')}</Badge>
          </div>
          <Input
            readOnly
            tabIndex={-1}
            aria-label={t('appearance.preview.field')}
            value={t('appearance.preview.fieldValue')}
          />
          <div className="flex items-center gap-3 rounded-lg bg-accent p-3 text-accent-foreground">
            <Avatar aria-hidden="true">
              <AvatarFallback className="bg-muted text-muted-foreground">
                {t('appearance.preview.row').slice(0, 1)}
              </AvatarFallback>
            </Avatar>
            <div className="min-w-0">
              <p className="font-medium">{t('appearance.preview.row')}</p>
              <p className="truncate text-xs">{t('appearance.preview.rowText')}</p>
            </div>
          </div>
        </fieldset>
      </SectionCard>

      {saved ? <FormStatus>{t('appearance.saved')}</FormStatus> : null}
      <FormError message={translate(error)}>
        {conflict ? (
          <Button type="button" variant="outline" onClick={onReload}>
            {t('appearance.reload')}
          </Button>
        ) : null}
      </FormError>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={pending || hexInvalid}>
          {pending ? t('appearance.saving') : t('appearance.save')}
        </Button>
        <Button
          type="button"
          variant="outline"
          disabled={pending}
          onClick={() => {
            pick(null);
            setLook({ ...DEFAULT_APPEARANCE });
          }}
        >
          {t('appearance.reset')}
        </Button>
      </div>
    </form>
  );
}
