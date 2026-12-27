import { Button } from '@omni/ui/components/button';
import { FieldGroup, FieldSet } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import type { FormEvent, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

import type { ContactFields } from '../../domain/contact';

export interface ContactFormProps {
  /** Accessible name of the form. */
  label: string;
  initial: ContactFields;
  /** Whether the person may type. A read-only form shows the values only. */
  canEdit: boolean;
  pending: boolean;
  saved?: boolean;
  submitLabel: string;
  pendingLabel: string;
  error?: Message;
  fieldErrors: Record<string, string>;
  onSubmit: (fields: ContactFields) => void;
  /** What goes beside the error: reload after a conflict, a link to the duplicate. */
  errorActions?: ReactNode;
  /** Buttons after the submit one (cancel). */
  extra?: ReactNode;
  idPrefix: string;
}

/** Name, email and phone: the same form creates and edits a contact. */
export function ContactForm(props: ContactFormProps) {
  const { initial, canEdit, pending, saved, error, fieldErrors, idPrefix } = props;
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    props.onSubmit({
      name: String(f.get('name') ?? ''),
      email: String(f.get('email') ?? ''),
      phone: String(f.get('phone') ?? ''),
    });
  };
  return (
    <form noValidate onSubmit={submit} aria-label={props.label}>
      <FieldGroup>
        <FieldSet grid disabled={!canEdit || pending}>
          <TextField
            id={`${idPrefix}-name`}
            name="name"
            label={t('contacts.detail.name')}
            defaultValue={initial.name}
            maxLength={200}
            error={translate(fieldErrors.name)}
          />
          <TextField
            id={`${idPrefix}-email`}
            name="email"
            type="email"
            autoComplete="off"
            label={t('contacts.detail.email')}
            defaultValue={initial.email}
            maxLength={254}
            error={translate(fieldErrors.email)}
          />
          <TextField
            id={`${idPrefix}-phone`}
            name="phone"
            type="tel"
            autoComplete="off"
            label={t('contacts.detail.phone')}
            defaultValue={initial.phone}
            maxLength={40}
            error={translate(fieldErrors.phone)}
          />
        </FieldSet>
        {saved ? <FormStatus>{t('contacts.detail.saved')}</FormStatus> : null}
        <FormError message={translate(error)}>{props.errorActions}</FormError>
        {canEdit ? (
          <div className="flex flex-wrap gap-2">
            <Button type="submit" disabled={pending}>
              {pending ? props.pendingLabel : props.submitLabel}
            </Button>
            {props.extra}
          </div>
        ) : (
          <p className="text-muted-foreground">{t('contacts.detail.readOnly')}</p>
        )}
      </FieldGroup>
    </form>
  );
}
