import { Button } from '@omni/ui/components/button';
import { FIELD_GRID } from '@omni/ui/components/field';
import { FormError } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import {
  type IssuerFields,
  issuerFieldsOf,
  MAX_DISPLAY_NAME,
  PROVIDER_KINDS,
  type Provider,
  type ProviderFields,
  type ProviderKind,
} from '../../domain/sso';

export interface ProviderFormProps {
  /** The provider being edited; without it the form adds one. */
  initial?: Provider;
  busy: boolean;
  error?: Message;
  fieldErrors: Record<string, string>;
  onSubmit: (fields: ProviderFields) => void;
}

/** The issuer of a stored provider, back into the template's fields (best effort). */
function issuerOf(p: Provider): IssuerFields {
  switch (p.kind) {
    case 'entra_id':
      return { directoryId: /login\.microsoftonline\.com\/([^/]+)/.exec(p.issuer)?.[1] ?? '' };
    case 'keycloak': {
      const m = /^(.*)\/realms\/([^/]+)$/.exec(p.issuer);
      return { baseUrl: m?.[1] ?? '', realm: m?.[2] ?? '' };
    }
    case 'okta':
      return { baseUrl: p.issuer };
    case 'oidc':
      return { issuer: p.issuer };
    case 'google_workspace':
      return {};
  }
}

/** The details of a provider: its template, the issuer fields the template asks for, the client. */
export function ProviderForm({ initial, busy, error, fieldErrors, onSubmit }: ProviderFormProps) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const [kind, setKind] = useState<ProviderKind>(initial?.kind ?? 'oidc');
  const issuer = initial ? issuerOf(initial) : {};
  const fields = issuerFieldsOf(kind);

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const d = new FormData(e.currentTarget);
    const get = (k: string) => String(d.get(k) ?? '').trim();
    onSubmit({
      kind,
      displayName: get('displayName'),
      issuer: { issuer: get('issuer'), directoryId: get('directoryId'), baseUrl: get('baseUrl'), realm: get('realm') },
      clientId: get('clientId'),
      clientSecret: get('clientSecret'),
      groupsClaim: get('groupsClaim'),
      hostedDomain: kind === 'google_workspace' ? get('hostedDomain') : '',
    });
  };
  const err = (name: string) => translate(fieldErrors[name]);

  return (
    <form onSubmit={submit} className={FIELD_GRID} noValidate>
      <SelectField
        id="provider-kind"
        label={t('ssoSettings.providerForm.kind')}
        value={kind}
        disabled={initial !== undefined}
        onValueChange={(v) => setKind(v as ProviderKind)}
        options={PROVIDER_KINDS.map((k) => ({ value: k, label: t(`sso.kinds.${k}`) }))}
      />
      <TextField
        id="provider-display-name"
        name="displayName"
        label={t('ssoSettings.providerForm.displayName')}
        hint={t('ssoSettings.providerForm.displayNameHint')}
        defaultValue={initial?.displayName ?? ''}
        maxLength={MAX_DISPLAY_NAME}
        required
        error={err('display_name')}
      />
      {fields.includes('issuer') ? (
        <TextField
          id="provider-issuer"
          name="issuer"
          type="url"
          label={t('ssoSettings.providerForm.issuer')}
          hint={t('ssoSettings.providerForm.issuerHint')}
          defaultValue={issuer.issuer ?? ''}
          required
          error={err('issuer.issuer') ?? err('issuer')}
        />
      ) : null}
      {fields.includes('directoryId') ? (
        <TextField
          id="provider-directory-id"
          name="directoryId"
          label={t('ssoSettings.providerForm.directoryId')}
          hint={t('ssoSettings.providerForm.directoryIdHint')}
          defaultValue={issuer.directoryId ?? ''}
          required
          error={err('issuer.directory_id') ?? err('issuer')}
        />
      ) : null}
      {fields.includes('baseUrl') ? (
        <TextField
          id="provider-base-url"
          name="baseUrl"
          type="url"
          label={t('ssoSettings.providerForm.baseUrl')}
          hint={t('ssoSettings.providerForm.baseUrlHint')}
          defaultValue={issuer.baseUrl ?? ''}
          required
          error={err('issuer.base_url') ?? err('issuer')}
        />
      ) : null}
      {fields.includes('realm') ? (
        <TextField
          id="provider-realm"
          name="realm"
          label={t('ssoSettings.providerForm.realm')}
          defaultValue={issuer.realm ?? ''}
          required
          error={err('issuer.realm')}
        />
      ) : null}
      <TextField
        id="provider-client-id"
        name="clientId"
        label={t('ssoSettings.providerForm.clientId')}
        defaultValue={initial?.clientId ?? ''}
        required
        autoComplete="off"
        error={err('client_id')}
      />
      <TextField
        id="provider-client-secret"
        name="clientSecret"
        type="password"
        autoComplete="new-password"
        label={t('ssoSettings.providerForm.clientSecret')}
        hint={initial ? t('ssoSettings.providerForm.clientSecretKeep') : undefined}
        required={initial === undefined}
        error={err('client_secret')}
      />
      <TextField
        id="provider-groups-claim"
        name="groupsClaim"
        label={t('ssoSettings.providerForm.groupsClaim')}
        hint={t('ssoSettings.providerForm.groupsClaimHint')}
        defaultValue={initial?.groupsClaim ?? ''}
        error={err('groups_claim')}
      />
      {kind === 'google_workspace' ? (
        <TextField
          id="provider-hosted-domain"
          name="hostedDomain"
          label={t('ssoSettings.providerForm.hostedDomain')}
          hint={t('ssoSettings.providerForm.hostedDomainHint')}
          defaultValue={initial?.hostedDomain ?? ''}
          error={err('hosted_domain')}
        />
      ) : null}
      <FormError message={translate(error)} />
      <div>
        <Button type="submit" disabled={busy}>
          {busy
            ? t('ssoSettings.providerForm.saving')
            : initial
              ? t('ssoSettings.providerForm.save')
              : t('ssoSettings.providerForm.create')}
        </Button>
      </div>
    </form>
  );
}
