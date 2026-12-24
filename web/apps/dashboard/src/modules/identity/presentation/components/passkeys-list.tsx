import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { FieldGroup } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { TextField } from '@omni/ui/components/text-field';
import { useTranslation } from 'react-i18next';

import { MAX_PASSKEY_NAME } from '../../domain/passkey';

/** One passkey, with its dates already written for the person (spec 0046). */
export interface PasskeyRow {
  id: string;
  name: string;
  added: string;
  lastUsed: string | null;
  synced: boolean;
}

/** What the section is doing: nothing, or asking what one action needs. */
export type PasskeysMode =
  | { kind: 'idle' }
  | { kind: 'add' }
  | { kind: 'rename'; id: string }
  | { kind: 'remove'; id: string };

export interface PasskeysListProps {
  rows: PasskeyRow[];
  /** The browser can create passkeys. */
  supported: boolean;
  mode: PasskeysMode;
  password: string;
  onPasswordChange: (password: string) => void;
  name: string;
  onNameChange: (name: string) => void;
  pending: boolean;
  error?: string;
  notice?: string;
  onAdd: () => void;
  onRename: (row: PasskeyRow) => void;
  onRemove: (row: PasskeyRow) => void;
  onCancel: () => void;
  onConfirm: () => void;
}

/** The passkeys of the person: add one (with the password), rename and remove (spec 0046 §4). */
export function PasskeysList(props: PasskeysListProps) {
  const { t } = useTranslation();
  const title = t('mfa.passkeys.title');
  const { mode } = props;
  const asking = (id: string) => (mode.kind === 'rename' || mode.kind === 'remove') && mode.id === id;

  const passwordForm = (confirm: string) => (
    <form
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        if (props.password) props.onConfirm();
      }}
    >
      <FieldGroup>
        <TextField
          id="passkey-password"
          label={t('mfa.password')}
          type="password"
          autoComplete="current-password"
          value={props.password}
          onChange={(e) => props.onPasswordChange(e.target.value)}
          autoFocus
        />
        <div className="flex gap-2">
          <Button type="submit" disabled={props.pending || !props.password}>
            {confirm}
          </Button>
          <Button type="button" variant="outline" onClick={props.onCancel}>
            {t('mfa.cancel')}
          </Button>
        </div>
      </FieldGroup>
    </form>
  );

  const renameForm = (
    <form
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        props.onConfirm();
      }}
    >
      <FieldGroup>
        <TextField
          id="passkey-name"
          label={t('mfa.passkeys.name')}
          value={props.name}
          maxLength={MAX_PASSKEY_NAME}
          onChange={(e) => props.onNameChange(e.target.value)}
          autoFocus
        />
        <div className="flex gap-2">
          <Button type="submit" disabled={props.pending}>
            {t('mfa.passkeys.save')}
          </Button>
          <Button type="button" variant="outline" onClick={props.onCancel}>
            {t('mfa.cancel')}
          </Button>
        </div>
      </FieldGroup>
    </form>
  );

  return (
    <SectionCard title={title}>
      <p className="text-sm text-muted-foreground">{t('mfa.passkeys.help')}</p>
      {props.rows.length > 0 ? (
        <ul aria-label={title} className="divide-y">
          {props.rows.map((row) => (
            <li key={row.id} className="flex flex-col gap-2 py-2">
              <div className="flex items-center gap-3">
                <div className="min-w-0 flex-1">
                  <p className="flex flex-wrap items-center gap-2">
                    <strong className="font-medium">{row.name}</strong>
                    {row.synced ? <Badge variant="secondary">{t('mfa.passkeys.synced')}</Badge> : null}
                  </p>
                  <p className="text-muted-foreground">
                    {t('mfa.passkeys.added', { date: row.added })}
                    {' · '}
                    {row.lastUsed ? t('mfa.devices.lastUsed', { date: row.lastUsed }) : t('mfa.devices.notUsed')}
                  </p>
                </div>
                <Button
                  type="button"
                  variant="outline"
                  disabled={props.pending}
                  aria-label={t('mfa.passkeys.renameOf', { name: row.name })}
                  onClick={() => props.onRename(row)}
                >
                  {t('mfa.passkeys.rename')}
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  disabled={props.pending}
                  aria-label={t('mfa.passkeys.removeOf', { name: row.name })}
                  onClick={() => props.onRemove(row)}
                >
                  {t('mfa.passkeys.remove')}
                </Button>
              </div>
              {asking(row.id) && mode.kind === 'rename' ? renameForm : null}
              {asking(row.id) && mode.kind === 'remove' ? (
                <>
                  <p className="text-sm text-muted-foreground">{t('mfa.passkeys.removeHelp')}</p>
                  {passwordForm(t('mfa.passkeys.remove'))}
                </>
              ) : null}
            </li>
          ))}
        </ul>
      ) : null}
      {mode.kind === 'add' ? (
        <>
          <p className="text-sm text-muted-foreground">{t('mfa.passkeys.addHelp')}</p>
          {passwordForm(t('mfa.continue'))}
        </>
      ) : null}
      <FormError message={props.error} />
      {props.notice ? <FormStatus>{props.notice}</FormStatus> : null}
      {mode.kind === 'add' ? null : props.supported ? (
        <Button type="button" className="w-fit" disabled={props.pending} onClick={props.onAdd}>
          {t('mfa.passkeys.add')}
        </Button>
      ) : (
        <p className="text-sm text-muted-foreground">{t('mfa.passkeys.errors.unsupported')}</p>
      )}
    </SectionCard>
  );
}
