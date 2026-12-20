import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Input } from '@omni/ui/components/input';
import { XIcon } from 'lucide-react';
import { type KeyboardEvent, type ReactNode, useId, useState } from 'react';
import { useTranslation } from 'react-i18next';

import {
  type EmailDefaults,
  type EmailReplyOptions,
  isEmailAddress,
  MAX_EMAIL_RECIPIENTS,
} from '../../domain/conversation';

export interface EmailReplyFieldsProps {
  defaults: EmailDefaults | null;
  /** What the agent changed; null keeps the defaults (the server applies the same ones). */
  value: EmailReplyOptions | null;
  onChange: (value: EmailReplyOptions) => void;
  disabled?: boolean;
}

/**
 * The mail side of a reply (spec 0035 §5): To (read only), CC and BCC as chips, the subject and
 * whether to quote the previous mail. Loaded with the composer of an email inbox only.
 */
export function EmailReplyFields({ defaults, value, onChange, disabled }: EmailReplyFieldsProps) {
  const { t } = useTranslation();
  const current: Required<EmailReplyOptions> = {
    cc: value?.cc ?? defaults?.cc ?? [],
    bcc: value?.bcc ?? [],
    subject: value?.subject ?? defaults?.subject ?? '',
    quotePrevious: value?.quotePrevious ?? defaults !== null,
  };
  const [showBcc, setShowBcc] = useState(current.bcc.length > 0);
  const set = (changes: EmailReplyOptions) => onChange({ ...current, ...changes });
  const subjectId = useId();
  return (
    <div className="flex flex-col gap-1.5 rounded-md border p-2 text-sm" data-testid="email-reply-fields">
      {defaults?.to ? (
        <p className="text-muted-foreground">{t('email.composer.to', { address: defaults.to })}</p>
      ) : null}
      <Chips
        label={t('email.composer.cc')}
        values={current.cc}
        disabled={disabled}
        onChange={(cc) => set({ cc })}
        action={
          showBcc ? null : (
            <button type="button" className="text-xs underline" onClick={() => setShowBcc(true)} disabled={disabled}>
              {t('email.composer.addBcc')}
            </button>
          )
        }
      />
      {showBcc ? (
        <Chips
          label={t('email.composer.bcc')}
          values={current.bcc}
          disabled={disabled}
          onChange={(bcc) => set({ bcc })}
        />
      ) : null}
      <div className="flex items-center gap-2">
        <label htmlFor={subjectId} className="w-14 shrink-0 text-muted-foreground">
          {t('email.composer.subject')}
        </label>
        <Input
          id={subjectId}
          value={current.subject}
          maxLength={998}
          disabled={disabled}
          onChange={(e) => set({ subject: e.target.value })}
          className="h-8"
        />
      </div>
      {defaults ? (
        <CheckboxField
          id={`${subjectId}-quote`}
          label={t('email.composer.quote')}
          checked={current.quotePrevious}
          disabled={disabled}
          onCheckedChange={(on) => set({ quotePrevious: on })}
        />
      ) : null}
    </div>
  );
}

function Chips({
  label,
  values,
  onChange,
  disabled,
  action,
}: {
  label: string;
  values: string[];
  onChange: (values: string[]) => void;
  disabled?: boolean;
  action?: ReactNode;
}) {
  const { t } = useTranslation();
  const id = useId();
  const [draft, setDraft] = useState('');
  const [problem, setProblem] = useState<string | null>(null);
  const commit = (raw: string): boolean => {
    const parts = raw
      .split(/[\s,;]+/)
      .map((p) => p.trim().toLowerCase())
      .filter(Boolean);
    if (parts.length === 0) return true;
    const bad = parts.find((p) => !isEmailAddress(p));
    if (bad) {
      setProblem(t('email.composer.invalidAddress', { address: bad }));
      return false;
    }
    const next = [...values];
    for (const p of parts) if (!next.includes(p)) next.push(p);
    if (next.length > MAX_EMAIL_RECIPIENTS) {
      setProblem(t('email.composer.tooMany', { count: MAX_EMAIL_RECIPIENTS }));
      return false;
    }
    setProblem(null);
    onChange(next);
    setDraft('');
    return true;
  };
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'Enter' || e.key === ',' || e.key === ';') {
      e.preventDefault();
      commit(draft);
    } else if (e.key === 'Backspace' && draft === '' && values.length > 0) {
      onChange(values.slice(0, -1));
    }
  };
  return (
    <div className="flex flex-col gap-0.5">
      <div className="flex flex-wrap items-center gap-1">
        <label htmlFor={id} className="w-14 shrink-0 text-muted-foreground">
          {label}
        </label>
        {values.map((v) => (
          <span key={v} className="flex items-center gap-1 rounded bg-muted px-1.5 py-0.5 text-xs">
            {v}
            <button
              type="button"
              aria-label={t('email.composer.remove', { address: v })}
              disabled={disabled}
              onClick={() => onChange(values.filter((x) => x !== v))}
            >
              <XIcon className="size-3" aria-hidden="true" />
            </button>
          </span>
        ))}
        <input
          id={id}
          type="email"
          className="min-w-32 flex-1 bg-transparent text-sm outline-none"
          placeholder={t('email.composer.addressPlaceholder')}
          value={draft}
          disabled={disabled}
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={onKey}
          onBlur={() => commit(draft)}
          aria-invalid={problem ? true : undefined}
        />
        {action}
      </div>
      {problem ? (
        <p className="text-xs text-destructive" role="alert">
          {problem}
        </p>
      ) : null}
    </div>
  );
}
