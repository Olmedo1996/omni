import { useSearch } from '@tanstack/react-router';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';

import type { MfaSetup } from '../../domain/mfa';
import { BackupCodesPanel } from '../components/backup-codes-panel';
import { MfaCard } from '../components/mfa-card';
import { MfaConfirmForm } from '../components/mfa-confirm-form';
import { MfaSetupPanel } from '../components/mfa-setup-panel';
import { useMfaMutations } from '../hooks/mutations/use-mfa-mutations';
import { useMfaStatus } from '../hooks/queries/use-mfa-status';
import { useBackupCodesPanel } from '../hooks/use-backup-codes-panel';
import { mfaErrorMessage, toMfaCardView } from '../view-models/mfa';

type Step =
  | { kind: 'idle' }
  | { kind: 'password' }
  | { kind: 'setup'; setup: MfaSetup }
  | { kind: 'codes'; codes: string[] }
  | { kind: 'disable' }
  | { kind: 'regenerate' };

function CodesStep({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  return <BackupCodesPanel {...useBackupCodesPanel(codes, onDone)} />;
}

/** Two-step sign-in in the profile (spec 0036 §4, §9). */
export function MfaSection() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const status = useMfaStatus();
  const m = useMfaMutations();
  // ?mfa=required: a company's request sent the person here to set it up (mfa-required.ts).
  const required = (useSearch({ strict: false }) as { mfa?: string }).mfa === 'required';
  const [step, setStep] = useState<Step>({ kind: 'idle' });
  const [password, setPassword] = useState('');
  const [code, setCode] = useState('');
  const [backup, setBackup] = useState({ on: false, value: '' });
  const [done, setDone] = useState<string>();

  const view = status.data ? toMfaCardView(status.data) : undefined;
  // A company requires it: open the setup at once.
  useEffect(() => {
    if ((required || view?.required) && step.kind === 'idle' && view && !view.enabled) setStep({ kind: 'password' });
  }, [required, view, step.kind]);

  const reset = (next: Step = { kind: 'idle' }) => {
    setPassword('');
    setCode('');
    setBackup({ on: false, value: '' });
    for (const x of [m.start, m.verify, m.disable, m.regenerate]) x.reset();
    setStep(next);
  };
  const err = (e: unknown) => translate(mfaErrorMessage(e));

  let body: React.ReactNode;
  switch (step.kind) {
    case 'password':
      body = (
        <MfaConfirmForm
          id="mfa-start"
          password={{ value: password, onChange: setPassword }}
          submitLabel={t('mfa.continue')}
          pending={m.start.isPending}
          error={err(m.start.error)}
          onSubmit={() => m.start.mutate(password, { onSuccess: (setup) => reset({ kind: 'setup', setup }) })}
          onCancel={() => reset()}
        />
      );
      break;
    case 'setup':
      body = (
        <MfaSetupPanel
          setup={step.setup}
          code={code}
          onCodeChange={setCode}
          pending={m.verify.isPending}
          error={err(m.verify.error)}
          onSubmit={() => m.verify.mutate(code, { onSuccess: (codes) => reset({ kind: 'codes', codes }) })}
          onCancel={() => reset()}
        />
      );
      break;
    case 'codes':
      body = (
        <CodesStep
          codes={step.codes}
          onDone={() => {
            setDone(t('mfa.done'));
            reset();
          }}
        />
      );
      break;
    case 'disable':
      body = (
        <MfaConfirmForm
          id="mfa-disable"
          help={t('mfa.disableHelp')}
          password={{ value: password, onChange: setPassword }}
          code={{ value: code, onChange: setCode }}
          backup={{
            ...backup,
            onChange: (value) => setBackup({ ...backup, value }),
            onToggle: () => setBackup({ on: !backup.on, value: '' }),
          }}
          submitLabel={t('mfa.disable')}
          pending={m.disable.isPending}
          error={err(m.disable.error)}
          onSubmit={() =>
            m.disable.mutate(
              { password, factor: backup.on ? { backupCode: backup.value } : { code } },
              {
                onSuccess: () => {
                  setDone(t('mfa.disabledDone'));
                  reset();
                },
              },
            )
          }
          onCancel={() => reset()}
        />
      );
      break;
    case 'regenerate':
      body = (
        <MfaConfirmForm
          id="mfa-regenerate"
          help={t('mfa.regenerateHelp')}
          code={{ value: code, onChange: setCode }}
          submitLabel={t('mfa.newBackupCodes')}
          pending={m.regenerate.isPending}
          error={err(m.regenerate.error)}
          onSubmit={() => m.regenerate.mutate(code, { onSuccess: (codes) => reset({ kind: 'codes', codes }) })}
          onCancel={() => reset()}
        />
      );
      break;
    default:
      body = undefined;
  }

  return (
    <MfaCard
      enabled={view?.enabled ?? false}
      required={view?.required ?? required}
      locked={view?.locked ?? false}
      lowCodes={view?.lowCodes ?? false}
      codesLeft={translate(view?.codesLeft)}
      loadError={status.error ? err(status.error) : undefined}
      done={step.kind === 'idle' ? done : undefined}
      step={body}
      onEnable={() => {
        setDone(undefined);
        reset({ kind: 'password' });
      }}
      onDisable={() => {
        setDone(undefined);
        reset({ kind: 'disable' });
      }}
      onRegenerate={() => {
        setDone(undefined);
        reset({ kind: 'regenerate' });
      }}
    />
  );
}
