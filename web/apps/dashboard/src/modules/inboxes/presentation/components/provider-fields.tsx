import { FieldGroup } from '@omni/ui/components/field';
import { TextField } from '@omni/ui/components/text-field';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';

import type { Provider } from '../../domain/inbox';
import { useProviderText } from '../view-models/provider-text';
import { EmailFields } from './email-fields';

export interface ProviderFieldsProps {
  provider: Provider;
  /** Value of each field by key. */
  values: Record<string, string>;
  onChange: (key: string, value: string) => void;
  /** Server field errors: `config.<key>` and `credentials.<key>`. */
  errors: Record<string, string>;
  /** Id prefix, so two forms on a page never share ids. */
  idPrefix: string;
  disabled?: boolean;
}

/**
 * The fields a channel asks for, generated from `GET /providers`. `secret` ones are password
 * inputs that the browser must not fill or remember. Fields omni makes itself are not shown.
 */
export function ProviderFields(props: ProviderFieldsProps) {
  // The mailbox form has presets and choices a generated list cannot give (spec 0035); a form
  // of only the passwords (new credentials) stays the generated list.
  const whole = props.provider.fields.some((f) => f.key === 'address');
  if (props.provider.capabilities.email && whole) return <EmailFields {...props} />;
  return <GeneratedFields {...props} />;
}

function GeneratedFields({ provider, values, onChange, errors, idPrefix, disabled }: ProviderFieldsProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const text = useProviderText();
  return (
    <FieldGroup>
      {provider.fields
        .filter((f) => !f.generated)
        .map((f) => {
          const secret = f.kind === 'secret';
          return (
            <TextField
              key={f.key}
              id={`${idPrefix}-${f.key}`}
              name={f.key}
              label={text.field(provider.key, f.key)}
              type={secret ? 'password' : 'text'}
              autoComplete={secret ? 'new-password' : 'off'}
              autoCapitalize="none"
              spellCheck={false}
              required={f.required}
              disabled={disabled}
              value={values[f.key] ?? ''}
              onChange={(e) => onChange(f.key, e.target.value)}
              hint={
                [text.hint(provider.key, f.key), secret ? t('inboxes.wizard.account.secretHint') : undefined]
                  .filter(Boolean)
                  .join(' ') || undefined
              }
              error={translate(errors[`${secret ? 'credentials' : 'config'}.${f.key}`])}
            />
          );
        })}
    </FieldGroup>
  );
}
