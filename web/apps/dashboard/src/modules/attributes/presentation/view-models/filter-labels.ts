// Labels of the filter builder and its chips: fields, operators and values, from the host's choices
// (inboxes, people, teams, channels) and the attributes' options.

import type { TFunction } from 'i18next';

import {
  type Condition,
  type FieldInfo,
  type FieldKind,
  type Op,
  PRIORITY_WORDS,
  SLA_WORDS,
  valueCount,
} from '../../domain/filter';

export interface Choice {
  value: string;
  label: string;
}

/** What the host page knows to offer: the company's inboxes, people, teams, channels and tags. */
export type Choices = Partial<Record<'inbox' | 'person' | 'team' | 'channel' | 'tag', Choice[]>>;

const CHANNELS = ['whatsapp', 'telegram', 'messenger', 'instagram', 'webchat', 'email', 'simulator'] as const;
const isChannel = (v: string): v is (typeof CHANNELS)[number] => (CHANNELS as readonly string[]).includes(v);

export function fieldLabel(t: TFunction, info: FieldInfo): string {
  if (info.attribute) {
    return info.ofContact
      ? t('attributes.filter.fields.contactAttr', { name: info.attribute.name })
      : info.attribute.name;
  }
  return t(`attributes.filter.fields.${info.field as 'inbox'}`);
}

export function opLabel(t: TFunction, kind: FieldKind, op: Op): string {
  if ((kind === 'time' || kind === 'date') && (op === 'gt' || op === 'lt')) return t(`attributes.filter.timeOps.${op}`);
  return t(`attributes.filter.ops.${op}`);
}

/** The fixed choices of a field, or null when its values are typed. */
export function valueChoices(t: TFunction, info: FieldInfo, choices: Choices): Choice[] | null {
  switch (info.kind) {
    case 'inbox':
      return choices.inbox ?? [];
    case 'person':
      return [{ value: 'none', label: t('attributes.filter.nobody') }, ...(choices.person ?? [])];
    case 'team':
      return [{ value: 'none', label: t('attributes.filter.noTeam') }, ...(choices.team ?? [])];
    case 'channel':
      return (choices.channel ?? []).map((c) =>
        isChannel(c.value) ? { ...c, label: t(`attributes.filter.channels.${c.value}`) } : c,
      );
    case 'priority':
      return PRIORITY_WORDS.map((w) => ({ value: w, label: t(`attributes.filter.priority.${w}`) }));
    case 'sla':
      return SLA_WORDS.map((w) => ({ value: w, label: t(`attributes.filter.sla.${w}`) }));
    case 'list':
      return (info.attribute?.options ?? []).map((o) => ({ value: o.id, label: o.label }));
    case 'bool':
    case 'checkbox':
      return [
        { value: 'true', label: t('attributes.filter.bool.true') },
        { value: 'false', label: t('attributes.filter.bool.false') },
      ];
    default:
      return null;
  }
}

/** The values of a condition as they read in a chip. */
export function valuesLabel(t: TFunction, info: FieldInfo, c: Condition, choices: Choices): string {
  if (valueCount(c.op) === 0) return '';
  if (c.op === 'before_days' || c.op === 'within_days')
    return t('attributes.filter.chipDays', { days: c.values[0] ?? '' });
  if (c.op === 'between') return `${c.values[0] ?? ''} – ${c.values[1] ?? ''}`;
  const fixed = valueChoices(t, info, choices);
  const label = (v: string) => fixed?.find((x) => x.value === v)?.label ?? v;
  return c.values.map(label).join(t('attributes.filter.or'));
}

/** A whole condition as one line: «Plan es Pro o Básico». */
export function conditionLabel(t: TFunction, info: FieldInfo, c: Condition, choices: Choices): string {
  return [fieldLabel(t, info), opLabel(t, info.kind, c.op), valuesLabel(t, info, c, choices)].filter(Boolean).join(' ');
}
