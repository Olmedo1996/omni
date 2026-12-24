import { Button } from '@omni/ui/components/button';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Textarea } from '@omni/ui/components/textarea';
import { getRouteApi } from '@tanstack/react-router';
import { type FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { MAX_COMMENT, type Rating } from '../../domain/csat';
import { ClosedError, NotFoundError } from '../../domain/errors';
import { RatingPicker } from '../components/rating-picker';
import { useAnswerSurvey, usePublicSurvey } from '../hooks/queries';

loadLazyTexts();

const route = getRouteApi('/public/survey/$token');

/**
 * The page the survey's link opens (spec 0042 §6): no session. The customer picks a face, may
 * add a comment and sends; while the survey is open they can change their answer.
 */
export function SurveyPage() {
  const { t, i18n } = useTranslation();
  const { token } = route.useParams();
  useDocumentTitle('csat.survey.title');
  const survey = usePublicSurvey(token);
  const answer = useAnswerSurvey(token);
  const [rating, setRating] = useState<Rating | null>(null);
  const [comment, setComment] = useState('');
  const [editing, setEditing] = useState(false);
  const [missing, setMissing] = useState(false);

  const labels = {
    1: t('csat.ratings.r1'),
    2: t('csat.ratings.r2'),
    3: t('csat.ratings.r3'),
    4: t('csat.ratings.r4'),
    5: t('csat.ratings.r5'),
  };

  if (survey.isPending) {
    return (
      <section aria-busy="true" aria-label={t('csat.survey.loading')} className="flex flex-col gap-3">
        <Skeleton className="h-8 w-48" />
        <Skeleton className="h-24 w-full" />
      </section>
    );
  }
  if (survey.error || !survey.data) {
    const notFound = survey.error instanceof NotFoundError;
    return (
      <section>
        <PageHeader title={t('csat.survey.title')} />
        <FormError message={t(notFound ? 'csat.survey.notFound' : 'common.errors.generic')} />
      </section>
    );
  }

  const s = survey.data;
  const until = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'long' }).format(s.expiresAt);
  const closed = !s.open || answer.error instanceof ClosedError;

  if (closed) {
    return (
      <section>
        <PageHeader title={t('csat.survey.title')} />
        <FormStatus>{t('csat.survey.closed')}</FormStatus>
      </section>
    );
  }

  if (s.response && !editing) {
    return (
      <section className="flex flex-col gap-4">
        <PageHeader title={t('csat.survey.thanks')} />
        <p className="text-sm">{labels[s.response.rating]}</p>
        <p className="text-muted-foreground text-sm">{t('csat.survey.thanksHint', { date: until })}</p>
        <Button
          variant="outline"
          onClick={() => {
            setRating(s.response?.rating ?? null);
            setComment(s.response?.comment ?? '');
            setEditing(true);
          }}
        >
          {t('csat.survey.change')}
        </Button>
      </section>
    );
  }

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (rating === null) {
      setMissing(true);
      return;
    }
    answer.mutate({ rating, comment }, { onSuccess: () => setEditing(false) });
  };

  return (
    <section className="flex flex-col gap-6">
      <PageHeader title={t('csat.survey.title')} />
      <form className="flex flex-col gap-5" onSubmit={submit} noValidate>
        <RatingPicker
          legend={t('csat.survey.question', { company: s.company })}
          labels={labels}
          value={rating}
          onChange={(r) => {
            setRating(r);
            setMissing(false);
          }}
          disabled={answer.isPending}
        />
        {missing ? <FormError message={t('csat.survey.pick')} /> : null}
        <label className="flex flex-col gap-1 text-sm" htmlFor="csat-comment">
          {t('csat.survey.commentLabel')}
          <Textarea
            id="csat-comment"
            value={comment}
            maxLength={MAX_COMMENT}
            rows={4}
            onChange={(e) => setComment(e.target.value)}
            disabled={answer.isPending}
          />
        </label>
        {answer.error && !(answer.error instanceof ClosedError) ? <FormError message={t('csat.survey.error')} /> : null}
        <Button type="submit" disabled={answer.isPending}>
          {answer.isPending ? t('csat.survey.sending') : t('csat.survey.send')}
        </Button>
      </form>
    </section>
  );
}
