import { Button } from '@omni/ui/components/button';
import { FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { CopyIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

/** A secret shown once, with a button to copy it (an API key or a webhook's signing secret). */
export function SecretView(props: {
  id: string;
  secret: string;
  label: string;
  usage: string;
  done: string;
  onDone: () => void;
}) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);
  return (
    <div className="flex flex-col gap-4">
      <label className="flex flex-col gap-1 text-sm" htmlFor={props.id}>
        {props.label}
        <div className="flex gap-2">
          <Input
            id={props.id}
            readOnly
            value={props.secret}
            className="font-mono text-xs"
            onFocus={(e) => e.target.select()}
          />
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              void navigator.clipboard?.writeText(props.secret).then(() => setCopied(true));
            }}
          >
            <CopyIcon aria-hidden />
            {t('apikeys.keys.secret.copy')}
          </Button>
        </div>
      </label>
      <p className="text-muted-foreground text-xs">{props.usage}</p>
      {copied ? <FormStatus>{t('apikeys.keys.secret.copied')}</FormStatus> : null}
      <div className="flex justify-end">
        <Button type="button" onClick={props.onDone}>
          {props.done}
        </Button>
      </div>
    </div>
  );
}
