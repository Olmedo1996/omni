import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';

import { type PasskeyRow, PasskeysList, type PasskeysMode } from '../components/passkeys-list';
import { passkeysSupported, usePasskeyMutations, usePasskeys } from '../hooks/mutations/use-passkeys';
import { mfaErrorMessage } from '../view-models/mfa';

/** Passkeys in the profile (spec 0046): add with the password, rename, remove. */
export function PasskeysSection({ timeZone }: { timeZone: string }) {
  const { t, i18n } = useTranslation();
  const translate = useTranslateMessage();
  const passkeys = usePasskeys();
  const m = usePasskeyMutations();
  const [mode, setMode] = useState<PasskeysMode>({ kind: 'idle' });
  const [password, setPassword] = useState('');
  const [name, setName] = useState('');
  const [notice, setNotice] = useState('');

  const rows = useMemo<PasskeyRow[]>(() => {
    const day = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeZone });
    return (passkeys.data ?? []).map((p) => ({
      id: p.id,
      name: p.name,
      added: day.format(p.createdAt),
      lastUsed: p.lastUsedAt ? day.format(p.lastUsedAt) : null,
      synced: p.synced,
    }));
  }, [passkeys.data, i18n.language, timeZone]);

  const start = (next: PasskeysMode, nextName = '') => {
    for (const x of [m.add, m.rename, m.remove]) x.reset();
    setPassword('');
    setName(nextName);
    setNotice('');
    setMode(next);
  };
  const done = (text: string) => {
    start({ kind: 'idle' });
    setNotice(text);
  };
  const confirm = () => {
    if (mode.kind === 'add') m.add.mutate({ password }, { onSuccess: () => done(t('mfa.passkeys.addedDone')) });
    if (mode.kind === 'rename')
      m.rename.mutate({ id: mode.id, name }, { onSuccess: () => done(t('mfa.passkeys.renamed')) });
    if (mode.kind === 'remove')
      m.remove.mutate({ id: mode.id, password }, { onSuccess: () => done(t('mfa.passkeys.removed')) });
  };
  const error = m.add.error ?? m.rename.error ?? m.remove.error ?? passkeys.error;

  return (
    <PasskeysList
      rows={rows}
      supported={passkeysSupported()}
      mode={mode}
      password={password}
      onPasswordChange={setPassword}
      name={name}
      onNameChange={setName}
      pending={m.add.isPending || m.rename.isPending || m.remove.isPending}
      error={translate(mfaErrorMessage(error))}
      notice={notice || undefined}
      onAdd={() => start({ kind: 'add' })}
      onRename={(row) => start({ kind: 'rename', id: row.id }, row.name)}
      onRemove={(row) => start({ kind: 'remove', id: row.id })}
      onCancel={() => start({ kind: 'idle' })}
      onConfirm={confirm}
    />
  );
}
