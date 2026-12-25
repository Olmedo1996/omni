import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { FieldDescription } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { SelectField } from '@omni/ui/components/select-field';
import { TextField } from '@omni/ui/components/text-field';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useTranslateMessage } from '@/shared/i18n/message';

import { canBePublic, checkItemSlug, helpCenterUrl, MAX_SOURCE_SLUG, type Source } from '../../domain/knowledge';
import { usePlaceSource } from '../hooks/mutations';
import { useCategories, useHelpCenter, useSourceStats } from '../hooks/queries';
import { errorMessage, fieldMessage, serverFieldErrors } from '../view-models/messages';

const NONE = 'none';

/**
 * Where an article or FAQ stands in the help center (spec 0049 §9): its category, whether it is
 * shown, its address, and its readers and votes of the last 30 days.
 */
export function HelpPlacement({ source, manage }: { source: Source; manage: boolean }) {
  // The notice lives here: the form starts over with each saved version, and must keep it.
  const [notice, setNotice] = useState('');
  return <PlacementForm key={source.version} source={source} manage={manage} notice={notice} setNotice={setNotice} />;
}

function PlacementForm({
  source,
  manage,
  notice,
  setNotice,
}: {
  source: Source;
  manage: boolean;
  notice: string;
  setNotice: (n: string) => void;
}) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const categories = useCategories();
  const center = useHelpCenter();
  const stats = useSourceStats(source.id);
  const place = usePlaceSource();
  const [isPublic, setPublic] = useState(source.public);
  const [category, setCategory] = useState(source.categoryId ?? NONE);
  const [slug, setSlug] = useState(source.slug ?? '');
  const publishable = canBePublic(source);
  const slugProblem = slug === '' ? null : checkItemSlug(slug);
  const server = serverFieldErrors(place.error);
  const url =
    center.data?.stored && source.slug ? helpCenterUrl(window.location.origin, center.data.slug, source.slug) : null;

  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    setNotice('');
    if (slugProblem) return;
    place.mutate(
      {
        id: source.id,
        version: source.version,
        change: {
          public: isPublic,
          categoryId: category === NONE ? null : category,
          ...(slug !== '' && slug !== source.slug ? { slug } : {}),
        },
      },
      { onSuccess: () => setNotice(t('knowledge.help.article.saved')) },
    );
  };

  return (
    <section aria-labelledby={`hp-${source.id}`} className="flex flex-col gap-3 border-t pt-4">
      <h3 id={`hp-${source.id}`} className="font-medium">
        {t('knowledge.help.article.section')}
      </h3>
      {stats.data ? (
        <dl className="grid grid-cols-2 gap-2 text-sm" aria-label={t('knowledge.help.article.stats')}>
          <div className="rounded-md border p-2">
            <dt className="text-muted-foreground">{t('knowledge.help.article.views')}</dt>
            <dd className="text-lg font-medium">{stats.data.views}</dd>
          </div>
          <div className="rounded-md border p-2">
            <dt className="text-muted-foreground">{t('knowledge.help.article.helpful')}</dt>
            <dd className="text-lg font-medium">
              {stats.data.helpful === null ? t('knowledge.help.article.helpfulNone') : `${stats.data.helpful} %`}
            </dd>
            {stats.data.helpful === null ? null : (
              <dd className="text-xs text-muted-foreground">
                {t('knowledge.help.article.votes', { yes: stats.data.yes, no: stats.data.no })}
              </dd>
            )}
          </div>
          <p className="col-span-2 text-xs text-muted-foreground">{t('knowledge.help.article.stats')}</p>
        </dl>
      ) : null}
      {manage ? (
        <form onSubmit={submit} className="flex flex-col gap-3" noValidate>
          <div className="flex flex-col gap-1">
            <CheckboxField
              id={`hp-public-${source.id}`}
              label={t('knowledge.help.article.public')}
              checked={isPublic}
              onCheckedChange={setPublic}
              disabled={!publishable && !isPublic}
            />
            <FieldDescription>
              {server.public ? t(server.public) : t('knowledge.help.article.publicHint')}
            </FieldDescription>
          </div>
          <SelectField
            id={`hp-category-${source.id}`}
            label={t('knowledge.help.article.category')}
            value={category}
            onValueChange={setCategory}
            options={[
              { value: NONE, label: t('knowledge.help.article.noCategory') },
              ...(categories.data ?? []).map((c) => ({ value: c.id, label: c.name })),
            ]}
          />
          <TextField
            id={`hp-slug-${source.id}`}
            label={t('knowledge.help.article.slug')}
            hint={t('knowledge.help.article.slugHint')}
            value={slug}
            maxLength={MAX_SOURCE_SLUG}
            error={slugProblem ? t(fieldMessage('slug', slugProblem)) : server.slug ? t(server.slug) : undefined}
            onChange={(e) => setSlug(e.target.value.toLowerCase())}
          />
          {url && source.public && source.status === 'published' ? (
            <a href={url} target="_blank" rel="noreferrer noopener" className="text-sm underline underline-offset-4">
              {url}
            </a>
          ) : null}
          {notice ? <FormStatus>{notice}</FormStatus> : null}
          {place.error && Object.keys(server).length === 0 ? (
            <FormError message={translate(errorMessage(place.error))} />
          ) : null}
          <div className="flex justify-end">
            <Button type="submit" variant="outline" disabled={place.isPending}>
              {t('knowledge.save')}
            </Button>
          </div>
        </form>
      ) : null}
    </section>
  );
}
