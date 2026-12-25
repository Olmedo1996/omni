import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Field, FieldDescription, FieldError, FieldLabel } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { Link } from '@tanstack/react-router';
import {
  ArrowDownIcon,
  ArrowUpIcon,
  CheckIcon,
  CopyIcon,
  ExternalLinkIcon,
  PencilIcon,
  Trash2Icon,
  XIcon,
} from 'lucide-react';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useInboxes } from '@/modules/inboxes';
import { useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import {
  type Category,
  categoryPath,
  checkHelpCenter,
  checkItemSlug,
  type HelpCenter,
  type HelpCenterFields,
  helpCenterUrl,
  MAX_CATEGORY_DESCRIPTION,
  MAX_CATEGORY_NAME,
  MAX_CENTER_NAME,
  MAX_LOGO_BYTES,
  MAX_WELCOME,
  move,
} from '../../domain/knowledge';
import {
  useCreateCategory,
  useHelpCenterLogo,
  useOrderCategories,
  useRemoveCategory,
  useSaveHelpCenter,
  useUpdateCategory,
} from '../hooks/mutations';
import { useCategories, useHelpCenter } from '../hooks/queries';
import { errorMessage, fieldMessage, serverFieldErrors } from '../view-models/messages';

loadLazyTexts();

const NO_CHAT = 'none';

/** /settings/knowledge/help-center (spec 0049 §9): the public help center and its categories. */
export function HelpCenterPage() {
  const { t } = useTranslation();
  useDocumentTitle('knowledge.help.title');
  const role = useActiveTenant().data?.role;
  const manage = role === 'admin' || role === 'supervisor';
  const center = useHelpCenter();
  // Lives here: the form starts over with each saved version, and the notice must survive it.
  const [notice, setNotice] = useState('');
  return (
    <PageContainer>
      <PageHeader title={t('knowledge.help.title')} description={t('knowledge.help.description')} />
      <p className="text-sm">
        <Link to="/settings/knowledge" className="underline underline-offset-4">
          ← {t('knowledge.title')}
        </Link>
      </p>
      {manage ? null : <p className="text-sm text-muted-foreground">{t('knowledge.readOnly')}</p>}
      {center.isPending ? (
        <Skeleton className="h-64 w-full" aria-busy="true" />
      ) : center.isError ? (
        <div role="alert" className="flex flex-col items-start gap-2 text-sm">
          {t('knowledge.loadError')}
          <Button type="button" size="sm" variant="outline" onClick={() => void center.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : (
        <>
          <SettingsForm
            key={center.data.version}
            center={center.data}
            manage={manage}
            notice={notice}
            setNotice={setNotice}
          />
          {center.data.stored ? <LogoSection center={center.data} manage={manage} /> : null}
          <CategoriesSection manage={manage} />
        </>
      )}
    </PageContainer>
  );
}

function SettingsForm({
  center,
  manage,
  notice,
  setNotice,
}: {
  center: HelpCenter;
  manage: boolean;
  notice: string;
  setNotice: (n: string) => void;
}) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const save = useSaveHelpCenter();
  const inboxes = useInboxes(false);
  const [fields, setFields] = useState<HelpCenterFields>({
    enabled: center.enabled,
    slug: center.slug,
    name: center.name,
    welcome: center.welcome,
    color: center.color,
    websiteUrl: center.websiteUrl,
    chatInboxId: center.chatInboxId,
    noindex: center.noindex,
  });
  const [local, setLocal] = useState<Record<string, string>>({});
  const server = Object.fromEntries(
    Object.entries(serverFieldErrors(save.error)).map(([k, v]) => [k === 'website_url' ? 'websiteUrl' : k, t(v)]),
  );
  const errors = { ...server, ...local };
  const set = <K extends keyof HelpCenterFields>(k: K, v: HelpCenterFields[K]) => setFields((f) => ({ ...f, [k]: v }));
  const url = helpCenterUrl(window.location.origin, center.slug);
  const chats = (inboxes.data ?? []).filter((i) => i.connection.provider === 'webchat');

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setNotice('');
    const problems: Record<string, string> = {};
    for (const [field, p] of Object.entries(checkHelpCenter(fields))) {
      problems[field] = t(fieldMessage(field === 'websiteUrl' ? 'website_url' : field, p));
    }
    setLocal(problems);
    if (Object.keys(problems).length > 0) return;
    save.mutate({ fields, version: center.version }, { onSuccess: () => setNotice(t('knowledge.help.saved')) });
  };

  return (
    <SectionCard title={t('knowledge.help.title')}>
      <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
        <div className="flex flex-col gap-1">
          <CheckboxField
            id="hc-enabled"
            label={t('knowledge.help.on')}
            checked={fields.enabled}
            onCheckedChange={(v) => set('enabled', v)}
            disabled={!manage}
          />
          <FieldDescription>{t('knowledge.help.onHint')}</FieldDescription>
        </div>
        <Field data-invalid={errors.slug ? true : undefined}>
          <FieldLabel htmlFor="hc-slug">{t('knowledge.help.address')}</FieldLabel>
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm text-muted-foreground">{helpCenterUrl(window.location.origin, '')}</span>
            <Input
              id="hc-slug"
              className="max-w-56"
              value={fields.slug}
              maxLength={40}
              disabled={!manage}
              aria-invalid={errors.slug ? true : undefined}
              onChange={(e) => set('slug', e.target.value.toLowerCase())}
            />
          </div>
          <FieldDescription>{t('knowledge.help.addressHint')}</FieldDescription>
          {errors.slug ? <FieldError>{errors.slug}</FieldError> : null}
        </Field>
        {center.stored ? (
          <div className="flex flex-wrap gap-2">
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => void navigator.clipboard?.writeText(url).then(() => setNotice(t('knowledge.help.copied')))}
            >
              <CopyIcon aria-hidden="true" />
              {t('knowledge.help.copy')}
            </Button>
            <Button type="button" variant="outline" size="sm" asChild>
              <a href={url} target="_blank" rel="noreferrer noopener">
                <ExternalLinkIcon aria-hidden="true" />
                {t('knowledge.help.open')}
              </a>
            </Button>
          </div>
        ) : (
          <p className="text-sm text-muted-foreground">{t('knowledge.help.notSaved')}</p>
        )}
        <TextField
          id="hc-name"
          label={t('knowledge.help.name')}
          value={fields.name}
          maxLength={MAX_CENTER_NAME}
          disabled={!manage}
          error={errors.name}
          onChange={(e) => set('name', e.target.value)}
        />
        <Field data-invalid={errors.welcome ? true : undefined}>
          <FieldLabel htmlFor="hc-welcome">{t('knowledge.help.welcome')}</FieldLabel>
          <Textarea
            id="hc-welcome"
            rows={2}
            value={fields.welcome}
            maxLength={MAX_WELCOME}
            disabled={!manage}
            onChange={(e) => set('welcome', e.target.value)}
          />
          {errors.welcome ? <FieldError>{errors.welcome}</FieldError> : null}
        </Field>
        <Field data-invalid={errors.color ? true : undefined}>
          <FieldLabel htmlFor="hc-color">{t('knowledge.help.color')}</FieldLabel>
          <div className="flex items-center gap-2">
            <input
              type="color"
              aria-label={t('knowledge.help.color')}
              value={/^#[0-9a-fA-F]{6}$/.test(fields.color) ? fields.color : '#2563eb'}
              disabled={!manage}
              onChange={(e) => set('color', e.target.value)}
              className="h-9 w-12 cursor-pointer rounded border"
            />
            <Input
              id="hc-color"
              className="max-w-32"
              value={fields.color}
              maxLength={7}
              disabled={!manage}
              onChange={(e) => set('color', e.target.value)}
            />
          </div>
          {errors.color ? <FieldError>{errors.color}</FieldError> : null}
        </Field>
        <TextField
          id="hc-website"
          label={t('knowledge.help.website')}
          hint={t('knowledge.help.websiteHint')}
          value={fields.websiteUrl}
          maxLength={500}
          disabled={!manage}
          error={errors.websiteUrl}
          onChange={(e) => set('websiteUrl', e.target.value)}
        />
        <div className="flex flex-col gap-1">
          <SelectField
            id="hc-chat"
            label={t('knowledge.help.chat')}
            value={fields.chatInboxId ?? NO_CHAT}
            disabled={!manage}
            onValueChange={(v) => set('chatInboxId', v === NO_CHAT ? null : v)}
            options={[
              { value: NO_CHAT, label: t('knowledge.help.chatNone') },
              ...chats.map((i) => ({ value: i.id, label: i.name })),
            ]}
            error={errors.chat_inbox_id}
          />
          <FieldDescription>{t('knowledge.help.chatHint')}</FieldDescription>
        </div>
        <CheckboxField
          id="hc-noindex"
          label={t('knowledge.help.noindex')}
          checked={fields.noindex}
          onCheckedChange={(v) => set('noindex', v)}
          disabled={!manage}
        />
        <Preview fields={fields} />
        {notice ? <FormStatus>{notice}</FormStatus> : null}
        {save.error && Object.keys(server).length === 0 ? (
          <FormError message={translate(errorMessage(save.error))} />
        ) : null}
        {manage ? (
          <div className="flex justify-end">
            <Button type="submit" disabled={save.isPending}>
              {t('knowledge.save')}
            </Button>
          </div>
        ) : null}
      </form>
    </SectionCard>
  );
}

/** How the top of the public page will look with these settings. */
function Preview({ fields }: { fields: HelpCenterFields }) {
  const { t } = useTranslation();
  const color = /^#[0-9a-fA-F]{6}$/.test(fields.color) ? fields.color : '#2563eb';
  return (
    <figure className="flex flex-col gap-1">
      <figcaption className="text-sm font-medium">{t('knowledge.help.preview')}</figcaption>
      <div className="rounded-lg p-5 text-white" style={{ background: color }} aria-hidden="true">
        <p className="text-lg font-semibold">{fields.name || '…'}</p>
        {fields.welcome ? <p className="text-sm opacity-90">{fields.welcome}</p> : null}
        <div className="mt-3 h-9 max-w-sm rounded-md bg-white/90" />
      </div>
    </figure>
  );
}

function LogoSection({ center, manage }: { center: HelpCenter; manage: boolean }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const logo = useHelpCenterLogo();
  const [notice, setNotice] = useState('');
  const [problem, setProblem] = useState('');
  const fieldErrors = serverFieldErrors(logo.error);
  const shown = problem || (fieldErrors.file ? t(fieldErrors.file) : '');
  const pick = (file: File | undefined) => {
    setNotice('');
    setProblem('');
    if (!file) return;
    if (file.size > MAX_LOGO_BYTES) {
      setProblem(t('knowledge.help.logoTooLarge'));
      return;
    }
    logo.mutate(file, { onSuccess: () => setNotice(t('knowledge.help.logoSaved')) });
  };
  return (
    <SectionCard title={t('knowledge.help.logo')}>
      <div className="flex flex-wrap items-center gap-4">
        {center.hasLogo ? (
          <img
            src={`/help/${center.slug}/logo?v=${center.version}`}
            alt={t('knowledge.help.logo')}
            className="h-12 w-auto rounded border bg-white p-1"
          />
        ) : null}
        {manage ? (
          <>
            <label className="inline-flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-sm hover:bg-muted">
              {t('knowledge.help.logoUpload')}
              <input
                type="file"
                accept="image/png,image/jpeg,image/webp"
                className="sr-only"
                onChange={(e) => pick(e.target.files?.[0])}
              />
            </label>
            {center.hasLogo ? (
              <Button
                type="button"
                variant="ghost"
                onClick={() => logo.mutate(null, { onSuccess: () => setNotice(t('knowledge.help.logoRemoved')) })}
              >
                {t('knowledge.help.logoRemove')}
              </Button>
            ) : null}
          </>
        ) : null}
      </div>
      <FieldDescription>{t('knowledge.help.logoHint')}</FieldDescription>
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {shown ? (
        <p role="alert" className="text-sm text-destructive">
          {shown}
        </p>
      ) : null}
      {logo.error && !shown ? <FormError message={translate(errorMessage(logo.error))} /> : null}
    </SectionCard>
  );
}

function CategoriesSection({ manage }: { manage: boolean }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const list = useCategories();
  const create = useCreateCategory();
  const order = useOrderCategories();
  const remove = useRemoveCategory();
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [editing, setEditing] = useState<string | null>(null);
  const [notice, setNotice] = useState('');
  const cats = list.data ?? [];
  const failure = create.error ?? order.error ?? remove.error;

  const add = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (name.trim() === '') return;
    create.mutate(
      { name, description },
      {
        onSuccess: () => {
          setName('');
          setDescription('');
          setNotice(t('knowledge.help.categories.created'));
        },
      },
    );
  };
  const shift = (i: number, by: -1 | 1) =>
    order.mutate(
      move(cats, i, by).map((c) => c.id),
      { onSuccess: () => setNotice(t('knowledge.help.categories.moved')) },
    );

  return (
    <SectionCard title={t('knowledge.help.categories.title')}>
      <p className="text-sm text-muted-foreground">{t('knowledge.help.categories.description')}</p>
      {list.isPending ? (
        <Skeleton className="h-24 w-full" aria-busy="true" />
      ) : cats.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('knowledge.help.categories.empty')}</p>
      ) : (
        <ol className="flex flex-col divide-y rounded-md border" aria-label={t('knowledge.help.categories.title')}>
          {cats.map((c, i) =>
            editing === c.id ? (
              <li key={c.id} className="p-3">
                <CategoryEditor
                  category={c}
                  onDone={(saved) => {
                    setEditing(null);
                    if (saved) setNotice(t('knowledge.help.categories.saved'));
                  }}
                />
              </li>
            ) : (
              <li key={c.id} className="flex flex-wrap items-center gap-2 p-3">
                <div className="min-w-0 flex-1">
                  <span className="font-medium">{c.name}</span>
                  <span className="ml-2 text-xs text-muted-foreground">
                    {categoryPath(c.slug)} · {t('knowledge.help.categories.count', { count: c.sources })}
                  </span>
                  {c.description ? <p className="truncate text-sm text-muted-foreground">{c.description}</p> : null}
                </div>
                {manage ? (
                  <div className="flex gap-1">
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={t('knowledge.help.categories.up', { name: c.name })}
                      disabled={i === 0 || order.isPending}
                      onClick={() => shift(i, -1)}
                    >
                      <ArrowUpIcon aria-hidden="true" />
                    </Button>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={t('knowledge.help.categories.down', { name: c.name })}
                      disabled={i === cats.length - 1 || order.isPending}
                      onClick={() => shift(i, 1)}
                    >
                      <ArrowDownIcon aria-hidden="true" />
                    </Button>
                    <Button
                      type="button"
                      size="icon"
                      variant="ghost"
                      aria-label={t('knowledge.help.categories.edit', { name: c.name })}
                      onClick={() => setEditing(c.id)}
                    >
                      <PencilIcon aria-hidden="true" />
                    </Button>
                    <ConfirmDialog
                      trigger={
                        <Button
                          type="button"
                          size="icon"
                          variant="ghost"
                          aria-label={t('knowledge.help.categories.remove', { name: c.name })}
                        >
                          <Trash2Icon aria-hidden="true" />
                        </Button>
                      }
                      title={t('knowledge.delete')}
                      description={t('knowledge.help.categories.removeConfirm', { name: c.name })}
                      confirmLabel={t('knowledge.delete')}
                      cancelLabel={t('knowledge.cancel')}
                      onConfirm={() =>
                        remove.mutate(c.id, { onSuccess: () => setNotice(t('knowledge.help.categories.removed')) })
                      }
                    />
                  </div>
                ) : null}
              </li>
            ),
          )}
        </ol>
      )}
      {manage ? (
        <form onSubmit={add} className="flex flex-wrap items-end gap-2">
          <TextField
            id="hc-cat-name"
            label={t('knowledge.help.categories.name')}
            value={name}
            maxLength={MAX_CATEGORY_NAME}
            onChange={(e) => setName(e.target.value)}
          />
          <TextField
            id="hc-cat-desc"
            label={t('knowledge.help.categories.descriptionField')}
            value={description}
            maxLength={MAX_CATEGORY_DESCRIPTION}
            onChange={(e) => setDescription(e.target.value)}
          />
          <Button type="submit" disabled={create.isPending || name.trim() === ''}>
            {t('knowledge.help.categories.add')}
          </Button>
        </form>
      ) : null}
      {notice ? <FormStatus>{notice}</FormStatus> : null}
      {failure ? (
        <p role="alert" className="text-sm text-destructive">
          {translate(errorMessage(failure))}
        </p>
      ) : null}
    </SectionCard>
  );
}

function CategoryEditor({ category, onDone }: { category: Category; onDone: (saved: boolean) => void }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const update = useUpdateCategory();
  const [name, setName] = useState(category.name);
  const [slug, setSlug] = useState(category.slug);
  const [description, setDescription] = useState(category.description);
  const slugProblem = checkItemSlug(slug, 80);
  const server = serverFieldErrors(update.error);
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    if (slugProblem || name.trim() === '') return;
    update.mutate(
      { id: category.id, version: category.version, change: { name, slug, description } },
      { onSuccess: () => onDone(true) },
    );
  };
  return (
    <form onSubmit={submit} className="flex flex-wrap items-end gap-2" noValidate>
      <TextField
        id={`cat-name-${category.id}`}
        label={t('knowledge.help.categories.name')}
        value={name}
        maxLength={MAX_CATEGORY_NAME}
        error={server.name ? t(server.name) : undefined}
        onChange={(e) => setName(e.target.value)}
      />
      <TextField
        id={`cat-slug-${category.id}`}
        label={t('knowledge.help.categories.slug')}
        value={slug}
        maxLength={80}
        error={slugProblem ? t(fieldMessage('slug', slugProblem)) : server.slug ? t(server.slug) : undefined}
        onChange={(e) => setSlug(e.target.value.toLowerCase())}
      />
      <TextField
        id={`cat-desc-${category.id}`}
        label={t('knowledge.help.categories.descriptionField')}
        value={description}
        maxLength={MAX_CATEGORY_DESCRIPTION}
        onChange={(e) => setDescription(e.target.value)}
      />
      <Button type="submit" size="icon" aria-label={t('knowledge.save')} disabled={update.isPending}>
        <CheckIcon aria-hidden="true" />
      </Button>
      <Button
        type="button"
        size="icon"
        variant="ghost"
        aria-label={t('knowledge.cancel')}
        onClick={() => onDone(false)}
      >
        <XIcon aria-hidden="true" />
      </Button>
      {update.error && Object.keys(server).length === 0 ? (
        <p role="alert" className="w-full text-sm text-destructive">
          {translate(errorMessage(update.error))}
        </p>
      ) : null}
    </form>
  );
}
