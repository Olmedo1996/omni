import { TextField } from '@omni/ui/components/text-field';

import { digitsOnly } from '../../domain/mfa';

export interface MfaCodeFieldProps {
  id: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  error?: string;
  autoFocus?: boolean;
}

/** The 6 digits of an authenticator app: pasting "123 456" keeps the digits (spec 0036 §9). */
export function MfaCodeField({ id, label, value, onChange, error, autoFocus }: MfaCodeFieldProps) {
  return (
    <TextField
      id={id}
      label={label}
      value={value}
      onChange={(e) => onChange(digitsOnly(e.target.value))}
      inputMode="numeric"
      autoComplete="one-time-code"
      maxLength={7}
      autoFocus={autoFocus}
      error={error}
    />
  );
}
