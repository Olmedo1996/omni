import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import type { BackupCodesPanelProps } from '../components/backup-codes-panel';
import { copyCodes, downloadCodes, printCodes } from './mfa-codes';

/** The state and actions of the backup codes panel, for codes shown once. */
export function useBackupCodesPanel(codes: string[], onContinue: () => void): BackupCodesPanelProps {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  const [confirmed, setConfirmed] = useState(false);
  return {
    codes,
    copied,
    confirmed,
    onCopy: () => void copyCodes(codes).then(() => setCopied(true)),
    onDownload: () => downloadCodes(t('mfa.fileTitle'), codes),
    onPrint: printCodes,
    onConfirmChange: setConfirmed,
    onContinue,
  };
}
