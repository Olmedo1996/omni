import { Button } from '@omni/ui/components/button';
import { Input } from '@omni/ui/components/input';
import { Textarea } from '@omni/ui/components/textarea';
import { CheckIcon, CopyIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

/**
 * A read-only value to paste somewhere else, with a button to copy it. `multiline` shows it in a
 * text area, for a snippet of code.
 */
export function CopyField({
  value,
  label,
  help,
  multiline,
}: {
  value: string;
  label: string;
  help?: string;
  multiline?: boolean;
}) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    await navigator.clipboard.writeText(value);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };
  const button = (
    <Button type="button" variant="outline" onClick={() => void copy()} className="self-start">
      {copied ? <CheckIcon aria-hidden="true" /> : <CopyIcon aria-hidden="true" />}
      <span role="status">{copied ? t('inboxes.connection.copied') : t('inboxes.connection.copy')}</span>
    </Button>
  );
  return (
    <div className="flex flex-col gap-2">
      {help ? <p className="text-muted-foreground text-sm">{help}</p> : null}
      {multiline ? (
        <>
          <Textarea
            readOnly
            value={value}
            aria-label={label}
            rows={Math.min(12, value.split('\n').length + 1)}
            spellCheck={false}
            className="font-mono text-xs"
            onFocus={(e) => e.target.select()}
          />
          {button}
        </>
      ) : (
        <div className="flex gap-2">
          <Input readOnly value={value} aria-label={label} onFocus={(e) => e.target.select()} />
          {button}
        </div>
      )}
    </div>
  );
}
