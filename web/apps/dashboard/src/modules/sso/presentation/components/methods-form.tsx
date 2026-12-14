import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { XIcon } from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import { MAX_SESSION_HOURS, type Settings, type SettingsFields, SSO_ROLES, ssoOnlyBlockers } from '../../domain/sso';

export interface MethodsFormProps {
  settings: Settings;
  busy: boolean;
  saved: boolean;
  error?: Message;
  onSubmit: (fields: SettingsFields) => void;
}

/** How people sign in to the company and what the first sign-in creates (spec 0022 §5.5). */
export function MethodsForm({ settings, busy, saved, error, onSubmit }: MethodsFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [f, setF] = useState<SettingsFields>(settings);
  const set = <K extends keyof SettingsFields>(k: K, v: SettingsFields[K]) => setF((s) => ({ ...s, [k]: v }));
  const blockers = ssoOnlyBlockers(settings);
  const roles = SSO_ROLES.map((r) => ({ value: r, label: t(`sso.roles.${r}`) }));

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    onSubmit({ ...f, roleMapping: f.roleMapping.filter((r) => r.group.trim() !== '') });
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
      <CheckboxField
        id="sso-password-login"
        label={t('sso.methods.passwordLogin')}
        checked={f.passwordLoginEnabled}
        onCheckedChange={(v) => set('passwordLoginEnabled', v)}
      />
      <CheckboxField
        id="sso-only"
        label={t('sso.methods.ssoOnly')}
        checked={f.ssoOnly}
        // Turning it off is always possible; turning it on needs what the list below names.
        disabled={!f.ssoOnly && blockers.length > 0}
        onCheckedChange={(v) => set('ssoOnly', v)}
      />
      {!f.ssoOnly && blockers.length > 0 ? (
        <div className="text-sm text-muted-foreground">
          {t('sso.methods.ssoOnlyBlocked')}
          <ul className="ml-5 list-disc">
            {blockers.map((b) => (
              <li key={b}>
                {b === 'provider'
                  ? t('sso.methods.needsProvider')
                  : b === 'domain'
                    ? t('sso.methods.needsDomain')
                    : t('sso.methods.needsSession')}
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {f.ssoOnly ? (
        <CheckboxField
          id="sso-admins"
          label={t('sso.methods.appliesToAdmins')}
          checked={f.ssoAppliesToAdmins}
          onCheckedChange={(v) => set('ssoAppliesToAdmins', v)}
        />
      ) : null}
      <TextField
        id="sso-session-hours"
        type="number"
        min={1}
        max={MAX_SESSION_HOURS}
        label={t('sso.methods.sessionMaxHours')}
        value={String(f.sessionMaxHours)}
        onChange={(e) => set('sessionMaxHours', Number.parseInt(e.target.value, 10) || 1)}
      />
      <CheckboxField
        id="sso-auto-provision"
        label={t('sso.methods.autoProvision')}
        checked={f.autoProvision}
        onCheckedChange={(v) => set('autoProvision', v)}
      />
      <SelectField
        id="sso-default-role"
        label={t('sso.methods.defaultRole')}
        value={f.defaultRole}
        options={roles}
        onValueChange={(v) => set('defaultRole', v as SettingsFields['defaultRole'])}
      />
      <fieldset className="flex flex-col gap-2">
        <legend className="text-sm font-medium">{t('sso.methods.mapping')}</legend>
        <p className="text-sm text-muted-foreground">{t('sso.methods.mappingHint')}</p>
        {f.roleMapping.map((rule, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: rules have no id and keep their order.
          <div key={i} className="flex items-end gap-2">
            <div className="flex-1">
              <Input
                aria-label={t('sso.methods.group')}
                value={rule.group}
                maxLength={255}
                onChange={(e) =>
                  set(
                    'roleMapping',
                    f.roleMapping.map((r, j) => (j === i ? { ...r, group: e.target.value } : r)),
                  )
                }
              />
            </div>
            <SelectField
              id={`sso-rule-role-${i}`}
              label={t('sso.methods.role')}
              value={rule.role}
              options={roles}
              onValueChange={(v) =>
                set(
                  'roleMapping',
                  f.roleMapping.map((r, j) => (j === i ? { ...r, role: v as SettingsFields['defaultRole'] } : r)),
                )
              }
            />
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={t('sso.methods.removeRule', { group: rule.group })}
              onClick={() =>
                set(
                  'roleMapping',
                  f.roleMapping.filter((_, j) => j !== i),
                )
              }
            >
              <XIcon aria-hidden="true" />
            </Button>
          </div>
        ))}
        <div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => set('roleMapping', [...f.roleMapping, { group: '', role: 'agent' }])}
          >
            {t('sso.methods.addRule')}
          </Button>
        </div>
      </fieldset>
      {f.roleMapping.length > 0 ? (
        <CheckboxField
          id="sso-require-group"
          label={t('sso.methods.requireGroup')}
          checked={f.requireGroup}
          onCheckedChange={(v) => set('requireGroup', v)}
        />
      ) : null}
      <FormError message={translate(error)} />
      {saved ? <FormStatus>{t('sso.methods.saved')}</FormStatus> : null}
      <div>
        <Button type="submit" disabled={busy}>
          {busy ? t('sso.methods.saving') : t('sso.methods.save')}
        </Button>
      </div>
    </form>
  );
}
