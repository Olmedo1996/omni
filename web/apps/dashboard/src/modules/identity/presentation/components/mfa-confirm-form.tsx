import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { useTranslation } from 'react-i18next';

import { isCompleteCode } from '../../domain/mfa';
import { MfaCodeField } from './mfa-code-field';

export interface MfaConfirmFormProps {
  id: string;
  help?: string;
  /** Ask for the password (start and turn off). */
  password?: { value: string; onChange: (v: string) => void };
  /** Ask for a code of the app, or a backup code when backup is set (turn off). */
  code?: { value: string; onChange: (v: string) => void };
  backup?: { on: boolean; value: string; onChange: (v: string) => void; onToggle: () => void };
  submitLabel: string;
  pending: boolean;
  error?: string;
  onSubmit: () => void;
  onCancel: () => void;
}

/** The password and/or a code that a step of two-step sign-in asks for. */
export function MfaConfirmForm(props: MfaConfirmFormProps) {
  const { t } = useTranslation();
  const usingBackup = props.backup?.on === true;
  const codeOk =
    !props.code || (usingBackup ? (props.backup?.value.trim().length ?? 0) > 0 : isCompleteCode(props.code.value));
  const ready = (!props.password || props.password.value.length > 0) && codeOk;
  return (
    <form
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        if (ready) props.onSubmit();
      }}
    >
      <FieldGroup>
        {props.help ? <p className="text-sm text-muted-foreground">{props.help}</p> : null}
        {props.password ? (
          <TextField
            id={`${props.id}-password`}
            label={t('mfa.password')}
            type="password"
            autoComplete="current-password"
            autoFocus
            value={props.password.value}
            onChange={(e) => props.password?.onChange(e.target.value)}
          />
        ) : null}
        {props.code && !usingBackup ? (
          <MfaCodeField
            id={`${props.id}-code`}
            label={t('mfa.code')}
            value={props.code.value}
            onChange={props.code.onChange}
            autoFocus={!props.password}
          />
        ) : null}
        {props.backup?.on ? (
          <TextField
            id={`${props.id}-backup`}
            label={t('mfa.backupCode')}
            autoComplete="off"
            value={props.backup.value}
            onChange={(e) => props.backup?.onChange(e.target.value)}
          />
        ) : null}
        {props.backup ? (
          <Button type="button" variant="link" className="w-fit px-0" onClick={props.backup.onToggle}>
            {t(usingBackup ? 'mfa.useApp' : 'mfa.useBackup')}
          </Button>
        ) : null}
        <FormError message={props.error} />
        <div className="flex gap-2">
          <Button type="submit" disabled={props.pending || !ready}>
            {props.submitLabel}
          </Button>
          <Button type="button" variant="outline" onClick={props.onCancel}>
            {t('mfa.cancel')}
          </Button>
        </div>
      </FieldGroup>
    </form>
  );
}
