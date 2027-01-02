import { Button } from '@omni/ui/components/button';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Link } from '@tanstack/react-router';
import { CheckCircle2Icon, CircleIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { useAiProviders } from '@/modules/ai';
import { useInboxes } from '@/modules/inboxes';
import { useReplies } from '@/modules/replies';
import { useTeams } from '@/modules/teams';
import { useCompanyInvitations, useCompanyMembers } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { firstSteps, progress, STEP_LINKS, type Step } from '../../domain/steps';

loadLazyTexts();

/**
 * Settings → Primeros pasos (spec 0071): what a new company sets up before its team answers,
 * each step marked from what the company already has, with a link to where it is done.
 */
export function FirstStepsPage() {
  const { t } = useTranslation();
  useDocumentTitle('onboarding.title');
  const inboxes = useInboxes(false).data;
  const members = useCompanyMembers().data;
  const invitations = useCompanyInvitations(true).data;
  const teams = useTeams().data;
  const replies = useReplies('all').data;
  const providers = useAiProviders().data;
  const people = members && invitations ? members.length + invitations.length : undefined;
  const steps = firstSteps({
    inboxes: inboxes?.length,
    people,
    teams: teams?.length,
    replies: replies?.length,
    aiProviders: providers?.length,
  });
  const { done, total } = progress(steps);
  return (
    <PageContainer>
      <PageHeader title={t('onboarding.title')} description={t('onboarding.description')} />
      <p className="text-sm font-medium" aria-live="polite">
        {done === total ? t('onboarding.allDone') : t('onboarding.progress', { done, total })}
      </p>
      <ol className="flex flex-col divide-y rounded-lg border" aria-label={t('onboarding.title')}>
        {steps.map((s) => (
          <StepRow key={s.key} step={s} />
        ))}
      </ol>
    </PageContainer>
  );
}

function StepRow({ step }: { step: Step }) {
  const { t } = useTranslation();
  const title = t(`onboarding.steps.${step.key}.title`);
  return (
    <li className="flex items-start gap-3 p-4" aria-label={title}>
      {step.done ? (
        <CheckCircle2Icon aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-primary" />
      ) : (
        <CircleIcon aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-muted-foreground" />
      )}
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <p className="font-medium">
          {title}
          {step.optional ? (
            <span className="ml-2 text-xs text-muted-foreground">{t('onboarding.optional')}</span>
          ) : null}
        </p>
        <p className="text-sm text-muted-foreground">{t(`onboarding.steps.${step.key}.description`)}</p>
        {step.pending ? null : <p className="sr-only">{step.done ? t('onboarding.done') : t('onboarding.notDone')}</p>}
      </div>
      <Button asChild size="sm" variant={step.done ? 'outline' : 'default'}>
        <Link to={STEP_LINKS[step.key]}>{step.done ? t('onboarding.review') : t('onboarding.start')}</Link>
      </Button>
    </li>
  );
}
