import { Checkbox } from '@omni/ui/components/checkbox';
import { FieldGroup, FieldLegend, FieldSet } from '@omni/ui/components/field';
import { Label } from '@omni/ui/components/label';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { useTranslation } from 'react-i18next';
import { useTranslateMessage } from '@/shared/i18n/message';
import { LIMITS } from '@/shared/limits';

import type { Provider, ReplyPolicy, SenderNameStyle } from '../../domain/inbox';
import { useProviderText } from '../view-models/provider-text';

/** Step 1: the channels the installation offers, as radio buttons. */
export function ChannelStep({
  providers,
  selected,
  onSelect,
}: {
  providers: Provider[];
  selected: string;
  onSelect: (key: string) => void;
}) {
  const { t } = useTranslation();
  const text = useProviderText();
  return (
    <FieldSet>
      <FieldLegend>{t('inboxes.wizard.channel.legend')}</FieldLegend>
      <div className="flex flex-col gap-2">
        {providers.map((p) => (
          <label key={p.key} className="flex items-center gap-2 rounded-md border p-3">
            <input
              type="radio"
              name="provider"
              value={p.key}
              checked={selected === p.key}
              onChange={() => onSelect(p.key)}
            />
            {text.name(p.key)}
          </label>
        ))}
      </div>
    </FieldSet>
  );
}

export interface SettingsValues {
  name: string;
  replyPolicy: ReplyPolicy;
  reopenWindowDays: string;
  senderNameStyle: SenderNameStyle;
  businessName: string;
}

/** Step 3: name and settings, with the explanation of the reopen window. */
export function SettingsStep({
  values,
  errors,
  onChange,
}: {
  values: SettingsValues;
  errors: Record<string, string>;
  onChange: (changes: Partial<SettingsValues>) => void;
}) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  return (
    <FieldGroup>
      <TextField
        id="wizard-name"
        label={t('inboxes.general.name')}
        hint={t('inboxes.wizard.settings.nameHint')}
        value={values.name}
        maxLength={LIMITS.nameMax}
        required
        onChange={(e) => onChange({ name: e.target.value })}
        error={translate(errors.name)}
      />
      <SelectField
        id="wizard-reply-policy"
        label={t('inboxes.general.replyPolicy')}
        value={values.replyPolicy}
        onValueChange={(v) => onChange({ replyPolicy: v === 'assignee_only' ? 'assignee_only' : 'open' })}
        error={translate(errors.reply_policy)}
        options={(['open', 'assignee_only'] as const).map((p) => ({
          value: p,
          label: t(`inboxes.general.replyPolicies.${p}`),
        }))}
      />
      <TextField
        id="wizard-reopen"
        type="number"
        min={0}
        max={365}
        inputMode="numeric"
        label={t('inboxes.general.reopenWindowDays')}
        hint={t('inboxes.general.reopenHelp')}
        value={values.reopenWindowDays}
        onChange={(e) => onChange({ reopenWindowDays: e.target.value })}
        error={translate(errors.reopen_window_days)}
      />
      <SelectField
        id="wizard-sender-style"
        label={t('inboxes.general.senderNameStyle')}
        value={values.senderNameStyle}
        onValueChange={(v) => onChange({ senderNameStyle: v === 'professional' ? 'professional' : 'friendly' })}
        error={translate(errors.sender_name_style)}
        options={(['friendly', 'professional'] as const).map((s) => ({
          value: s,
          label: t(`inboxes.general.senderNameStyles.${s}`),
        }))}
      />
      <TextField
        id="wizard-business-name"
        label={t('inboxes.general.businessName')}
        hint={t('inboxes.general.businessNameHint')}
        value={values.businessName}
        maxLength={LIMITS.nameMax}
        onChange={(e) => onChange({ businessName: e.target.value })}
        error={translate(errors.business_name)}
      />
    </FieldGroup>
  );
}

export interface PersonOption {
  userId: string;
  displayName: string;
  email: string;
}

/** Step 4: who will see the inbox, as checkboxes. */
export function MembersStep({
  people,
  chosen,
  onToggle,
}: {
  people: PersonOption[];
  chosen: string[];
  onToggle: (userId: string, on: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <FieldSet>
      <FieldLegend>{t('inboxes.wizard.members.title')}</FieldLegend>
      <p className="text-muted-foreground text-sm">{t('inboxes.wizard.members.description')}</p>
      {people.length === 0 ? (
        <p className="text-muted-foreground">{t('inboxes.wizard.members.none')}</p>
      ) : (
        <div className="flex flex-col gap-2">
          {people.map((p) => (
            <div key={p.userId} className="flex items-center gap-2">
              <Checkbox
                id={`wizard-member-${p.userId}`}
                checked={chosen.includes(p.userId)}
                onCheckedChange={(on) => onToggle(p.userId, on === true)}
              />
              <Label htmlFor={`wizard-member-${p.userId}`} className="font-normal">
                {p.displayName} <span className="text-muted-foreground text-xs">{p.email}</span>
              </Label>
            </div>
          ))}
        </div>
      )}
    </FieldSet>
  );
}
