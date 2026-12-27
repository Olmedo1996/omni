import { Alert, AlertDescription } from '@omni/ui/components/alert';
import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldSet } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { type FormEvent, type ReactNode, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { formatDateTime } from '@/shared/i18n/format';
import { useTranslateMessage } from '@/shared/i18n/message';

import { VersionConflictError } from '../../domain/errors';
import {
  FIELD_MODES,
  type FieldMode,
  isColor,
  parseDomains,
  REPLY_TIMES,
  type ReplyTime,
  type WebchatInstall,
  type WebchatSettings,
} from '../../domain/webchat';
import { CopyField } from '../components/copy-field';
import {
  useReloadWebchatSettings,
  useRotateWebchatSecret,
  useSaveWebchatSettings,
  useWebchatInstall,
  useWebchatSettings,
} from '../hooks/webchat';
import { errorMessage, fieldErrors } from '../view-models/messages';

export type WebchatSectionId = 'appearance' | 'prechat' | 'security' | 'install';

/**
 * The tabs of a web chat inbox (spec 0028 §9). Every tab but «Instalación» edits a part of the
 * widget's settings and saves all of them with the version it loaded.
 */
export function WebchatSection({
  inboxId,
  section,
  timeZone,
}: {
  inboxId: string;
  section: WebchatSectionId;
  timeZone: string;
}) {
  if (section === 'install') return <InstallPanel inboxId={inboxId} timeZone={timeZone} />;
  return <SettingsPanel inboxId={inboxId} section={section} />;
}

function SettingsPanel({ inboxId, section }: { inboxId: string; section: Exclude<WebchatSectionId, 'install'> }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const settings = useWebchatSettings(inboxId);
  // Outside the form: a save changes the version, the form starts again and the result stays.
  const save = useSaveWebchatSettings(inboxId);
  const reload = useReloadWebchatSettings(inboxId);
  if (settings.isError) return <FormError message={t('webchat.loadError')} />;
  if (!settings.data) return <p role="status">{t('common.loading')}</p>;
  // key: after a save or a reload the form starts again from what the server has.
  const props = { settings: settings.data, save, reload, translate };
  return section === 'appearance' ? (
    <AppearanceForm key={settings.data.version} {...props} />
  ) : section === 'prechat' ? (
    <PrechatForm key={settings.data.version} {...props} />
  ) : (
    <SecurityForm key={settings.data.version} {...props} />
  );
}

interface FormProps {
  settings: WebchatSettings;
  save: ReturnType<typeof useSaveWebchatSettings>;
  reload: () => Promise<void>;
  translate: ReturnType<typeof useTranslateMessage>;
}

/** Draft of the settings and the save with its result: what the three forms share. */
function useDraft({ settings, save, reload }: FormProps) {
  const [draft, setDraft] = useState(settings);
  const change = (changes: Partial<WebchatSettings>) => {
    if (save.isSuccess || save.isError) save.reset();
    setDraft((d) => ({ ...d, ...changes }));
  };
  return { draft, change, save, reload, errors: fieldErrors(save.error) };
}

function SaveBar({
  draft,
  title,
  children,
  extraError,
  onSubmit,
}: {
  draft: ReturnType<typeof useDraft>;
  title: string;
  children: ReactNode;
  /** A problem found before sending; the form is not sent while there is one. */
  extraError?: string;
  onSubmit?: () => void;
}) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const { save } = draft;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (extraError) return;
    onSubmit?.();
    save.mutate(draft.draft);
  };
  const conflict = save.error instanceof VersionConflictError;
  return (
    <form noValidate onSubmit={submit} aria-label={title}>
      <FieldGroup>
        <FieldSet grid disabled={save.isPending}>
          {children}
        </FieldSet>
        {save.isSuccess ? <FormStatus>{t('webchat.saved')}</FormStatus> : null}
        {conflict ? (
          <FormError message={t('webchat.conflict')}>
            <Button type="button" variant="outline" onClick={() => void draft.reload()}>
              {t('webchat.reload')}
            </Button>
          </FormError>
        ) : (
          <FormError message={translate(save.error ? errorMessage(save.error) : undefined)} />
        )}
        <div>
          <Button type="submit" disabled={save.isPending}>
            {save.isPending ? t('webchat.saving') : t('webchat.save')}
          </Button>
        </div>
      </FieldGroup>
    </form>
  );
}

function AppearanceForm(props: FormProps) {
  const { translate } = props;
  const { t } = useTranslation();
  const d = useDraft(props);
  const s = d.draft;
  const colorError = isColor(s.color) ? undefined : t('common.fieldErrors.invalid');
  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_320px]">
      <SectionCard title={t('webchat.appearance.title')}>
        <SaveBar draft={d} title={t('webchat.appearance.title')} extraError={colorError}>
          <div className="flex items-end gap-2">
            <input
              type="color"
              aria-label={t('webchat.appearance.color')}
              value={isColor(s.color) ? s.color : '#000000'}
              onChange={(e) => d.change({ color: e.target.value })}
              className="h-9 w-12 cursor-pointer rounded-md border"
            />
            <div className="flex-1">
              <TextField
                id="webchat-color"
                label={t('webchat.appearance.color')}
                value={s.color}
                maxLength={7}
                spellCheck={false}
                onChange={(e) => d.change({ color: e.target.value.trim() })}
                hint={t('webchat.appearance.colorHint')}
                error={colorError ?? translate(d.errors.color)}
              />
            </div>
          </div>
          <TextField
            id="webchat-welcome-title"
            label={t('webchat.appearance.welcomeTitle')}
            value={s.welcomeTitle}
            maxLength={80}
            onChange={(e) => d.change({ welcomeTitle: e.target.value })}
            error={translate(d.errors.welcome_title)}
          />
          <TextAreaField
            id="webchat-welcome-tagline"
            label={t('webchat.appearance.welcomeTagline')}
            value={s.welcomeTagline}
            maxLength={240}
            onChange={(v) => d.change({ welcomeTagline: v })}
            error={translate(d.errors.welcome_tagline)}
          />
          <SelectField
            id="webchat-reply-time"
            label={t('webchat.appearance.replyTime')}
            value={s.replyTime}
            onValueChange={(v) => d.change({ replyTime: v as ReplyTime })}
            options={REPLY_TIMES.map((r) => ({ value: r, label: t(`webchat.appearance.replyTimes.${r}`) }))}
          />
          <SelectField
            id="webchat-position"
            label={t('webchat.appearance.position')}
            value={s.position}
            onValueChange={(v) => d.change({ position: v === 'left' ? 'left' : 'right' })}
            options={(['right', 'left'] as const).map((p) => ({
              value: p,
              label: t(`webchat.appearance.positions.${p}`),
            }))}
          />
          <div className="flex flex-col gap-1">
            <SelectField
              id="webchat-locale"
              label={t('webchat.appearance.locale')}
              value={s.locale}
              onValueChange={(v) => d.change({ locale: v === 'en' ? 'en' : 'es' })}
              options={(['es', 'en'] as const).map((l) => ({ value: l, label: t(`webchat.appearance.locales.${l}`) }))}
            />
            <p className="text-muted-foreground text-sm">{t('webchat.appearance.localeHint')}</p>
          </div>
          <div className="flex flex-col gap-1">
            <CheckboxField
              id="webchat-email-collect"
              label={t('webchat.appearance.emailCollect')}
              checked={s.emailCollect}
              onCheckedChange={(v) => d.change({ emailCollect: v })}
            />
            <p className="text-muted-foreground text-sm">{t('webchat.appearance.emailCollectHint')}</p>
          </div>
          <CheckboxField
            id="webchat-end-conversation"
            label={t('webchat.appearance.endConversation')}
            checked={s.endConversation}
            onCheckedChange={(v) => d.change({ endConversation: v })}
          />
          <div className="flex flex-col gap-1">
            <CheckboxField
              id="webchat-allow-attachments"
              label={t('webchat.appearance.allowAttachments')}
              checked={s.allowAttachments}
              onCheckedChange={(v) => d.change({ allowAttachments: v })}
            />
            <p className="text-muted-foreground text-sm">{t('webchat.appearance.allowAttachmentsHint')}</p>
          </div>
        </SaveBar>
      </SectionCard>
      <Preview settings={s} />
    </div>
  );
}

/**
 * What the visitor sees on opening the widget, drawn from the draft as the admin types. A
 * drawing, not the widget itself: the real one runs on another origin.
 */
function Preview({ settings: s }: { settings: WebchatSettings }) {
  const { t, i18n } = useTranslation();
  const color = isColor(s.color) ? s.color : '#1f93ff';
  const text = readableOn(color);
  const lng = s.locale === i18n.language ? undefined : s.locale;
  return (
    <section aria-label={t('webchat.appearance.preview')} className="flex flex-col gap-2">
      <h2 className="font-medium text-sm">{t('webchat.appearance.preview')}</h2>
      <div aria-hidden="true" className="overflow-hidden rounded-2xl border bg-background shadow-md">
        <div className="flex flex-col gap-1 p-4" style={{ background: color, color: text }}>
          <p className="font-semibold text-lg break-words">{s.welcomeTitle || ' '}</p>
          <p className="text-sm opacity-90 break-words">{s.welcomeTagline}</p>
        </div>
        <div className="flex flex-col gap-3 p-4">
          <p className="text-muted-foreground text-sm">{t(`webchat.appearance.replyTimes.${s.replyTime}`, { lng })}</p>
          <span
            className="rounded-md px-3 py-2 text-center font-medium text-sm"
            style={{ background: color, color: text }}
          >
            {t('webchat.appearance.previewStart', { lng })}
          </span>
        </div>
      </div>
      <div className={s.position === 'left' ? 'flex justify-start' : 'flex justify-end'} aria-hidden="true">
        <span className="size-12 rounded-full shadow-md" style={{ background: color }} />
      </div>
    </section>
  );
}

/** Black or white, whichever reads better on the color (as the widget does). */
function readableOn(hex: string): string {
  const n = Number.parseInt(hex.slice(1), 16);
  const lin = (c: number) => {
    const v = c / 255;
    return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  };
  const l = 0.2126 * lin((n >> 16) & 255) + 0.7152 * lin((n >> 8) & 255) + 0.0722 * lin(n & 255);
  return l > 0.4 ? '#111111' : '#ffffff';
}

function PrechatForm(props: FormProps) {
  const { translate } = props;
  const { t } = useTranslation();
  const d = useDraft(props);
  const s = d.draft;
  const fields = [
    ['prechatName', 'name', 'prechat_name'],
    ['prechatEmail', 'email', 'prechat_email'],
    ['prechatPhone', 'phone', 'prechat_phone'],
  ] as const;
  return (
    <SectionCard title={t('webchat.prechat.title')}>
      <SaveBar draft={d} title={t('webchat.prechat.title')}>
        <div className="flex flex-col gap-1">
          <CheckboxField
            id="webchat-prechat-enabled"
            label={t('webchat.prechat.enabled')}
            checked={s.prechatEnabled}
            onCheckedChange={(v) => d.change({ prechatEnabled: v })}
          />
          <p className="text-muted-foreground text-sm">{t('webchat.prechat.enabledHint')}</p>
        </div>
        <TextAreaField
          id="webchat-prechat-message"
          label={t('webchat.prechat.message')}
          value={s.prechatMessage}
          maxLength={240}
          disabled={!s.prechatEnabled}
          onChange={(v) => d.change({ prechatMessage: v })}
          error={translate(d.errors.prechat_message)}
        />
        {fields.map(([prop, label, field]) => (
          <SelectField
            key={prop}
            id={`webchat-${field}`}
            label={t(`webchat.prechat.${label}`)}
            value={s[prop]}
            disabled={!s.prechatEnabled}
            onValueChange={(v) => d.change({ [prop]: v as FieldMode })}
            options={FIELD_MODES.map((m) => ({ value: m, label: t(`webchat.prechat.modes.${m}`) }))}
            error={translate(d.errors[field])}
          />
        ))}
      </SaveBar>
    </SectionCard>
  );
}

function SecurityForm(props: FormProps) {
  const { settings, translate } = props;
  const { t } = useTranslation();
  const d = useDraft(props);
  const [text, setText] = useState(settings.allowedDomains.join('\n'));
  const parsed = parseDomains(text);
  const invalid =
    parsed.invalid.length > 0 ? t('webchat.security.domainsInvalid', { list: parsed.invalid.join(', ') }) : undefined;
  return (
    <SectionCard title={t('webchat.security.title')}>
      <SaveBar draft={d} title={t('webchat.security.title')} extraError={invalid}>
        <TextAreaField
          id="webchat-domains"
          label={t('webchat.security.domains')}
          value={text}
          rows={5}
          hint={t('webchat.security.domainsHint')}
          onChange={(v) => {
            setText(v);
            d.change({ allowedDomains: parseDomains(v).domains });
          }}
          error={invalid ?? translate(d.errors.allowed_domains)}
        />
        {parsed.domains.length === 0 ? (
          <Alert>
            <AlertDescription>{t('webchat.security.domainsEmpty')}</AlertDescription>
          </Alert>
        ) : null}
        <div className="flex flex-col gap-1">
          <CheckboxField
            id="webchat-hmac-required"
            label={t('webchat.security.hmacRequired')}
            checked={d.draft.hmacRequired}
            onCheckedChange={(v) => d.change({ hmacRequired: v })}
          />
          <p className="text-muted-foreground text-sm">{t('webchat.security.hmacRequiredHint')}</p>
        </div>
      </SaveBar>
    </SectionCard>
  );
}

function TextAreaField({
  id,
  label,
  value,
  onChange,
  hint,
  error,
  maxLength,
  rows = 3,
  disabled,
}: {
  id: string;
  label: string;
  value: string;
  onChange: (value: string) => void;
  hint?: string;
  error?: string;
  maxLength?: number;
  rows?: number;
  disabled?: boolean;
}) {
  const hintId = hint ? `${id}-hint` : undefined;
  const errorId = error ? `${id}-error` : undefined;
  return (
    <Field data-invalid={error ? true : undefined}>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Textarea
        id={id}
        value={value}
        rows={rows}
        maxLength={maxLength}
        disabled={disabled}
        aria-invalid={error ? true : undefined}
        aria-describedby={[hintId, errorId].filter(Boolean).join(' ') || undefined}
        onChange={(e) => onChange(e.target.value)}
      />
      {hint ? <FieldDescription id={hintId}>{hint}</FieldDescription> : null}
      <FieldError id={errorId}>{error}</FieldError>
    </Field>
  );
}

function InstallPanel({ inboxId, timeZone }: { inboxId: string; timeZone: string }) {
  const { t } = useTranslation();
  const install = useWebchatInstall(inboxId);
  if (install.isError) return <FormError message={t('webchat.loadError')} />;
  if (!install.data) return <p role="status">{t('common.loading')}</p>;
  const data = install.data;
  return (
    <div className="flex flex-col gap-6">
      <SectionCard title={t('webchat.install.title')}>
        <CopyField
          value={data.script}
          label={t('webchat.install.script')}
          help={t('webchat.install.steps')}
          multiline
        />
        <p className="text-muted-foreground text-sm">{t('webchat.install.domainsNote')}</p>
        <CopyField value={data.key} label={t('webchat.install.key')} help={t('webchat.install.keyHelp')} />
      </SectionCard>
      <SecretCard inboxId={inboxId} install={data} timeZone={timeZone} />
    </div>
  );
}

function SecretCard({ inboxId, install, timeZone }: { inboxId: string; install: WebchatInstall; timeZone: string }) {
  const { t, i18n } = useTranslation();
  const translate = useTranslateMessage();
  const [shown, setShown] = useState(false);
  const rotate = useRotateWebchatSecret(inboxId);
  const server = [
    "import { createHmac } from 'node:crypto';",
    '',
    '// The id of the user in your system, the same one the page sends.',
    "const identifierHash = createHmac('sha256', process.env.OMNI_WIDGET_SECRET)",
    '  .update(user.id)',
    "  .digest('hex');",
  ].join('\n');
  const page = [
    'Omni.setUser({',
    '  identifier: user.id,',
    '  identifierHash, // from your server',
    '  name: user.name,',
    '  email: user.email,',
    '});',
  ].join('\n');
  return (
    <SectionCard title={t('webchat.install.secretTitle')}>
      <p className="text-muted-foreground text-sm">{t('webchat.install.secretHelp')}</p>
      {shown ? (
        <CopyField value={install.hmacSecret} label={t('webchat.install.secret')} />
      ) : (
        <p>
          <span className="text-muted-foreground">{t('webchat.install.secret')}: </span>
          <span>{t('webchat.install.hidden')}</span>
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" onClick={() => setShown((v) => !v)} aria-pressed={shown}>
          {shown ? t('webchat.install.hide') : t('webchat.install.show')}
        </Button>
        <ConfirmDialog
          trigger={
            <Button type="button" variant="outline" disabled={rotate.isPending}>
              {rotate.isPending ? t('webchat.install.rotating') : t('webchat.install.rotate')}
            </Button>
          }
          title={t('webchat.install.rotateConfirm')}
          description={t('webchat.install.rotateDescription')}
          confirmLabel={t('webchat.install.rotateYes')}
          cancelLabel={t('webchat.install.cancel')}
          onConfirm={() => rotate.mutate()}
        />
      </div>
      {rotate.isSuccess ? <FormStatus>{t('webchat.install.rotated')}</FormStatus> : null}
      <FormError message={translate(rotate.error ? errorMessage(rotate.error) : undefined)} />
      {install.hmacPreviousUntil && install.hmacPreviousUntil > new Date() ? (
        <p className="text-muted-foreground text-sm">
          {t('webchat.install.previousUntil', {
            date: formatDateTime(install.hmacPreviousUntil, i18n.language, timeZone),
          })}
        </p>
      ) : null}
      <CopyField
        value={server}
        label={t('webchat.install.exampleServer')}
        help={t('webchat.install.exampleServer')}
        multiline
      />
      <CopyField
        value={page}
        label={t('webchat.install.examplePage')}
        help={t('webchat.install.examplePage')}
        multiline
      />
    </SectionCard>
  );
}
