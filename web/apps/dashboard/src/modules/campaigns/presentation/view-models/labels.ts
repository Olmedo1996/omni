import type { TFunction } from 'i18next';

import type { campaigns as texts } from '@/shared/i18n/locales/es/campaigns';

import type { Campaign, CampaignStatus } from '../../domain/campaign';

type ReasonKey = Exclude<keyof typeof texts.report.reason, 'other'>;
type FieldKey = Exclude<keyof typeof texts.editor.fields, 'attr'>;
export type EditorErrorKey = keyof typeof texts.editor.errors;
export type SettingsErrorKey = keyof typeof texts.settings.errors;

type Variant = 'default' | 'secondary' | 'destructive' | 'outline';

export function statusVariant(s: CampaignStatus): Variant {
  switch (s) {
    case 'running':
      return 'default';
    case 'scheduled':
    case 'paused':
      return 'secondary';
    case 'cancelled':
      return 'destructive';
    default:
      return 'outline';
  }
}

/** When the campaign goes out, went out or ended, in a line. */
export function whenText(t: TFunction, c: Campaign, fmt: Intl.DateTimeFormat): string {
  if (c.finishedAt) return t('campaigns.when.finished', { at: fmt.format(c.finishedAt) });
  if (c.startedAt) return t('campaigns.when.started', { at: fmt.format(c.startedAt) });
  if (c.scheduledAt) return t('campaigns.when.scheduled', { at: fmt.format(c.scheduledAt) });
  return t('campaigns.when.draft');
}

const REASONS = new Set<string>([
  'no_consent',
  'revoked',
  'no_phone',
  'no_email',
  'blocked',
  'contact_gone',
  'missing_variable',
  'cancelled',
  'send_error',
  'no_templates',
  'template_not_found',
  'template_variables',
]);

/** Why a recipient was not sent to, in words; an unknown code is shown as it is. */
export function reasonText(t: TFunction, reason: string): string {
  return REASONS.has(reason)
    ? t(`campaigns.report.reason.${reason as ReasonKey}`)
    : t('campaigns.report.reason.other', { reason });
}

/** The label of a contact field a variable takes. */
export function fieldText(t: TFunction, field: string, attrLabel: (key: string) => string): string {
  if (field.startsWith('attr.')) return t('campaigns.editor.fields.attr', { label: attrLabel(field.slice(5)) });
  return t(`campaigns.editor.fields.${field as FieldKey}`);
}
