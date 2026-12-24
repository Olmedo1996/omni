import { Button } from '@omni/ui/components/button';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useTranslateMessage } from '@/shared/i18n/message';
import { BackupCodesPanel } from '../components/backup-codes-panel';
import { LoginMfaStep } from '../components/login-mfa-step';
import { MfaSetupPanel } from '../components/mfa-setup-panel';
import { useMfaLogin } from '../hooks/mutations/use-mfa-mutations';
import { useBackupCodesPanel } from '../hooks/use-backup-codes-panel';
import { mfaErrorMessage } from '../view-models/mfa';

function CodesStep({ codes, onDone }: { codes: string[]; onDone: () => void }) {
  return <BackupCodesPanel {...useBackupCodesPanel(codes, onDone)} />;
}

export interface LoginMfaProps {
  challenge: string;
  mode: 'verify' | 'enroll';
  /** Which second steps the person has (spec 0046). */
  methods: { app: boolean; passkey: boolean };
  /** The session is open. */
  onDone: () => void;
  /** Back to email and password (the challenge is dropped). */
  onBack: () => void;
}

/** The second step of a login, or the setup a company requires (spec 0036 §4). */
export function LoginMfa({ challenge, mode, methods, onDone, onBack }: LoginMfaProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const { enrollStart, step } = useMfaLogin();
  const [useBackup, setUseBackup] = useState(false);
  const [code, setCode] = useState('');
  const [backupCode, setBackupCode] = useState('');
  const [codes, setCodes] = useState<string[]>();
  const [remember, setRemember] = useState(false);

  const submit = () =>
    step.mutate(
      { challenge, factor: useBackup ? { backupCode } : { code }, remember: mode === 'verify' && remember },
      {
        onSuccess: (res) => (res.backupCodes ? setCodes(res.backupCodes) : onDone()),
        onError: () => setCode(''),
      },
    );

  const submitPasskey = () =>
    step.mutate(
      { challenge, factor: 'passkey', remember },
      { onSuccess: (res) => (res.backupCodes ? setCodes(res.backupCodes) : onDone()) },
    );

  let enroll: React.ReactNode;
  if (mode === 'enroll') {
    if (codes) enroll = <CodesStep codes={codes} onDone={onDone} />;
    else if (enrollStart.data)
      enroll = (
        <MfaSetupPanel
          setup={enrollStart.data}
          code={code}
          onCodeChange={setCode}
          pending={step.isPending}
          onSubmit={submit}
        />
      );
    else
      enroll = (
        <Button type="button" disabled={enrollStart.isPending} onClick={() => enrollStart.mutate(challenge)}>
          {t('mfa.login.start')}
        </Button>
      );
  }

  return (
    <LoginMfaStep
      mode={mode}
      hasApp={methods.app}
      hasPasskey={methods.passkey}
      onUsePasskey={submitPasskey}
      useBackup={useBackup}
      onToggleBackup={() => {
        setUseBackup(!useBackup);
        step.reset();
      }}
      code={code}
      onCodeChange={setCode}
      backupCode={backupCode}
      onBackupCodeChange={setBackupCode}
      remember={remember}
      onRememberChange={setRemember}
      pending={step.isPending}
      error={translate(mfaErrorMessage(step.error ?? enrollStart.error))}
      onSubmit={submit}
      onBack={onBack}
      enroll={enroll}
    />
  );
}
