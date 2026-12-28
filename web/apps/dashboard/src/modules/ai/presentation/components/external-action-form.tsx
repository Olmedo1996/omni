import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FormError } from '@omni/ui/components/form-alert';
import { Label } from '@omni/ui/components/label';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { PlusIcon, Trash2Icon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import {
  EXTERNAL_LIMITS,
  type ExternalAuthKind,
  type ExternalFields,
  type ExternalIdentity,
  type ExternalMethod,
  type ExternalParamType,
  type ExternalProblem,
} from '../../domain/ai';

const METHODS: ExternalMethod[] = ['GET', 'POST'];
const AUTHS: ExternalAuthKind[] = ['none', 'bearer', 'header', 'basic'];
const IDENTITIES: ExternalIdentity[] = ['none', 'phone', 'identifier'];
const TYPES: ExternalParamType[] = ['text', 'number', 'boolean'];

export interface ExternalActionFormProps {
  value: ExternalFields;
  hasCredential: boolean;
  /** Shown after a first try to save. */
  problems: ExternalProblem[];
  error?: string;
  busy: boolean;
  onChange: (v: ExternalFields) => void;
  onSubmit: () => void;
  onCancel: () => void;
}

/** The form of an external action of the assistant (spec 0064 §4.3). It only takes props. */
export function ExternalActionForm({
  value: f,
  hasCredential,
  problems,
  error,
  busy,
  onChange,
  onSubmit,
  onCancel,
}: ExternalActionFormProps) {
  const { t } = useTranslation();
  const set = <K extends keyof ExternalFields>(k: K, v: ExternalFields[K]) => onChange({ ...f, [k]: v });
  const problem = (p: ExternalProblem) => (problems.includes(p) ? t(`ai.external.problems.${p}`) : undefined);
  const urlError = problem('url') ?? problem('placeholder') ?? problem('identity');
  return (
    <form
      className="flex flex-col gap-4"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
    >
      {error ? <FormError>{error}</FormError> : null}
      <SectionCard title={t('ai.external.basics')}>
        <div className="flex flex-col gap-4">
          <TextField
            id="external-name"
            label={t('ai.external.name')}
            maxLength={EXTERNAL_LIMITS.name}
            value={f.name}
            error={problem('name')}
            onChange={(e) => set('name', e.target.value)}
          />
          <div className="flex flex-col gap-1">
            <Label htmlFor="external-description">{t('ai.external.description')}</Label>
            <Textarea
              id="external-description"
              rows={3}
              maxLength={EXTERNAL_LIMITS.description}
              value={f.description}
              aria-describedby="external-description-hint"
              aria-invalid={problem('description') ? true : undefined}
              onChange={(e) => set('description', e.target.value)}
            />
            <p id="external-description-hint" className="text-xs text-muted-foreground">
              {t('ai.external.descriptionHint')}
            </p>
            {problem('description') ? <p className="text-xs text-destructive">{problem('description')}</p> : null}
          </div>
          <SelectField
            id="external-method"
            label={t('ai.external.method')}
            value={f.method}
            onValueChange={(v) => set('method', v as ExternalMethod)}
            options={METHODS.map((m) => ({ value: m, label: t(`ai.external.methods.${m}`) }))}
          />
          <TextField
            id="external-url"
            label={t('ai.external.url')}
            hint={t('ai.external.urlHint', {
              param: '{{dato}}',
              phone: '{{contact.phone}}',
              identifier: '{{contact.identifier}}',
            })}
            maxLength={EXTERNAL_LIMITS.url}
            inputMode="url"
            className="font-mono text-xs"
            value={f.url}
            error={urlError}
            onChange={(e) => set('url', e.target.value)}
          />
          <div className="flex flex-col gap-1">
            <SelectField
              id="external-identity"
              label={t('ai.external.identity')}
              value={f.identity}
              onValueChange={(v) => set('identity', v as ExternalIdentity)}
              options={IDENTITIES.map((m) => ({ value: m, label: t(`ai.external.identities.${m}`) }))}
            />
            <p className="text-xs text-muted-foreground">{t('ai.external.identityHint')}</p>
          </div>
          <CheckboxField
            id="external-enabled"
            label={t('ai.external.enabled')}
            checked={f.enabled}
            onCheckedChange={(v) => set('enabled', v)}
          />
        </div>
      </SectionCard>

      <SectionCard title={t('ai.external.params')}>
        <div className="flex flex-col gap-3">
          {problem('params') ? <p className="text-xs text-destructive">{problem('params')}</p> : null}
          {f.params.map((p, i) => {
            const n = i + 1;
            const edit = (patch: Partial<typeof p>) =>
              set(
                'params',
                f.params.map((x, j) => (j === i ? { ...x, ...patch } : x)),
              );
            return (
              // biome-ignore lint/suspicious/noArrayIndexKey: rows are edited in place and have no id
              <div key={i} className="grid gap-2 rounded-md border p-3 sm:grid-cols-[1fr_10rem_auto]">
                <TextField
                  id={`external-param-${i}`}
                  label={t('ai.external.paramName', { n })}
                  className="font-mono text-xs"
                  maxLength={32}
                  value={p.name}
                  onChange={(e) => edit({ name: e.target.value })}
                />
                <SelectField
                  id={`external-param-type-${i}`}
                  label={t('ai.external.paramType', { n })}
                  value={p.type}
                  onValueChange={(v) => edit({ type: v as ExternalParamType })}
                  options={TYPES.map((x) => ({ value: x, label: t(`ai.external.paramTypes.${x}`) }))}
                />
                <div className="flex items-end gap-2 pb-2">
                  <CheckboxField
                    id={`external-param-required-${i}`}
                    label={t('ai.external.paramRequired')}
                    checked={p.required}
                    onCheckedChange={(v) => edit({ required: v })}
                  />
                  <Button
                    type="button"
                    size="icon"
                    variant="ghost"
                    aria-label={`${t('ai.external.remove')} ${p.name || n}`}
                    onClick={() =>
                      set(
                        'params',
                        f.params.filter((_, j) => j !== i),
                      )
                    }
                  >
                    <Trash2Icon aria-hidden="true" />
                  </Button>
                </div>
                <div className="sm:col-span-3">
                  <TextField
                    id={`external-param-desc-${i}`}
                    label={t('ai.external.paramDescription', { n })}
                    maxLength={200}
                    value={p.description}
                    onChange={(e) => edit({ description: e.target.value })}
                  />
                </div>
              </div>
            );
          })}
          <div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={f.params.length >= EXTERNAL_LIMITS.params}
              onClick={() => set('params', [...f.params, { name: '', type: 'text', description: '', required: true }])}
            >
              <PlusIcon aria-hidden="true" />
              {t('ai.external.addParam')}
            </Button>
          </div>
        </div>
      </SectionCard>

      <SectionCard title={t('ai.external.auth')}>
        <div className="flex flex-col gap-4">
          <SelectField
            id="external-auth"
            label={t('ai.external.auth')}
            value={f.authKind}
            onValueChange={(v) => set('authKind', v as ExternalAuthKind)}
            options={AUTHS.map((m) => ({ value: m, label: t(`ai.external.auths.${m}`) }))}
          />
          {f.authKind === 'header' ? (
            <TextField
              id="external-auth-header"
              label={t('ai.external.authHeader')}
              className="font-mono text-xs"
              maxLength={64}
              value={f.authHeader}
              error={problem('authHeader')}
              onChange={(e) => set('authHeader', e.target.value)}
            />
          ) : null}
          {f.authKind !== 'none' ? (
            <TextField
              id="external-credential"
              type="password"
              autoComplete="off"
              label={t('ai.external.credential')}
              hint={
                hasCredential
                  ? t('ai.external.credentialSaved')
                  : f.authKind === 'basic'
                    ? t('ai.external.credentialBasic')
                    : undefined
              }
              maxLength={2048}
              value={f.credential ?? ''}
              error={problem('credential')}
              onChange={(e) => set('credential', e.target.value === '' ? null : e.target.value)}
            />
          ) : null}
          <div className="flex flex-col gap-2">
            <p className="text-sm font-medium">{t('ai.external.headers')}</p>
            {f.headers.map((h, i) => {
              const n = i + 1;
              const edit = (patch: Partial<typeof h>) =>
                set(
                  'headers',
                  f.headers.map((x, j) => (j === i ? { ...x, ...patch } : x)),
                );
              return (
                // biome-ignore lint/suspicious/noArrayIndexKey: rows are edited in place and have no id
                <div key={i} className="grid items-end gap-2 sm:grid-cols-[1fr_1fr_auto]">
                  <TextField
                    id={`external-header-${i}`}
                    label={t('ai.external.headerName', { n })}
                    className="font-mono text-xs"
                    maxLength={64}
                    value={h.name}
                    onChange={(e) => edit({ name: e.target.value })}
                  />
                  <TextField
                    id={`external-header-value-${i}`}
                    label={t('ai.external.headerValue', { n })}
                    className="font-mono text-xs"
                    maxLength={1024}
                    value={h.value}
                    onChange={(e) => edit({ value: e.target.value })}
                  />
                  <Button
                    type="button"
                    size="icon"
                    variant="ghost"
                    className="mb-2"
                    aria-label={`${t('ai.external.remove')} ${h.name || n}`}
                    onClick={() =>
                      set(
                        'headers',
                        f.headers.filter((_, j) => j !== i),
                      )
                    }
                  >
                    <Trash2Icon aria-hidden="true" />
                  </Button>
                </div>
              );
            })}
            <div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={f.headers.length >= EXTERNAL_LIMITS.headers}
                onClick={() => set('headers', [...f.headers, { name: '', value: '' }])}
              >
                <PlusIcon aria-hidden="true" />
                {t('ai.external.addHeader')}
              </Button>
            </div>
          </div>
        </div>
      </SectionCard>

      <SectionCard title={t('ai.external.response')}>
        <div className="flex flex-col gap-4">
          {f.method === 'POST' ? (
            <div className="flex flex-col gap-1">
              <Label htmlFor="external-body">{t('ai.external.body')}</Label>
              <Textarea
                id="external-body"
                rows={4}
                className="font-mono text-xs"
                maxLength={EXTERNAL_LIMITS.body}
                value={f.body}
                aria-describedby="external-body-hint"
                onChange={(e) => set('body', e.target.value)}
              />
              <p id="external-body-hint" className="text-xs text-muted-foreground">
                {t('ai.external.bodyHint', { param: '{{dato}}' })}
              </p>
              {problem('body') ? <p className="text-xs text-destructive">{problem('body')}</p> : null}
            </div>
          ) : null}
          <TextField
            id="external-fields"
            label={t('ai.external.fields')}
            hint={t('ai.external.fieldsHint')}
            className="font-mono text-xs"
            value={f.fields.join(', ')}
            onChange={(e) =>
              set(
                'fields',
                e.target.value
                  .split(',')
                  .map((x) => x.trim())
                  .filter((x, i, all) => x !== '' || i === all.length - 1)
                  .slice(0, EXTERNAL_LIMITS.fields),
              )
            }
            onBlur={() =>
              set(
                'fields',
                f.fields.filter((x) => x !== ''),
              )
            }
          />
        </div>
      </SectionCard>

      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" onClick={onCancel}>
          {t('ai.cancel')}
        </Button>
        <Button type="submit" disabled={busy}>
          {t('ai.save')}
        </Button>
      </div>
    </form>
  );
}
