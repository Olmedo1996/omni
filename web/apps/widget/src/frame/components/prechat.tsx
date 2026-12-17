import { useState } from 'preact/hooks';

import type { ContactFields } from '../api';
import { missingPrechat } from '../controller';
import { useController, useT } from '../use-controller';

const types = { name: 'text', email: 'email', phone: 'tel' } as const;
const autocomplete = { name: 'name', email: 'email', phone: 'tel' } as const;

export function Prechat() {
  const [c, s] = useController();
  const t = useT();
  const [values, setValues] = useState<ContactFields>({});
  const [busy, setBusy] = useState(false);
  if (!s.config || !s.visitor) return null;
  const fields = missingPrechat(s.config, s.visitor);
  return (
    <form
      class="prechat"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        setBusy(true);
        void c.submitPrechat(values).finally(() => setBusy(false));
      }}
    >
      <h2 class="section-title">{t('prechat.title')}</h2>
      {s.config.prechat.message && <p class="muted">{s.config.prechat.message}</p>}
      {fields.map((f) => {
        const id = `prechat-${f}`;
        const err = s.fieldErrors[f];
        const required = s.config?.prechat[f] === 'required';
        return (
          <div class="field" key={f}>
            <label for={id}>
              {t(`prechat.${f}`)} {!required && <span class="muted">{t('prechat.optional')}</span>}
            </label>
            <input
              id={id}
              // Text, email and tel take the same attributes; the typings only list them apart.
              type={types[f] as 'text'}
              autocomplete={autocomplete[f]}
              required={required}
              maxLength={f === 'email' ? 320 : 120}
              aria-invalid={!!err}
              aria-describedby={err ? `${id}-err` : undefined}
              value={values[f] ?? ''}
              onInput={(e) => setValues({ ...values, [f]: (e.target as HTMLInputElement).value })}
            />
            {err && (
              <p id={`${id}-err`} class="field-err">
                {t(err)}
              </p>
            )}
          </div>
        );
      })}
      <button type="submit" class="btn primary wide" disabled={busy}>
        {t('prechat.submit')}
      </button>
    </form>
  );
}
