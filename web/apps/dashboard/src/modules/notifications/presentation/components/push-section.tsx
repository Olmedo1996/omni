import { Button } from '@omni/ui/components/button';
import { FormError } from '@omni/ui/components/form-alert';
import { SectionCard } from '@omni/ui/components/section-card';
import { useTranslation } from 'react-i18next';

import type { PushProblem, PushState } from '../../domain/push';

/** "Turn on notifications in this browser", with why it cannot when it cannot (spec 0030 §9). */
export function PushSection({
  state,
  problem,
  busy,
  onEnable,
  onDisable,
}: {
  state: PushState;
  problem: PushProblem;
  busy: boolean;
  onEnable: () => void;
  onDisable: () => void;
}) {
  const { t } = useTranslation();
  const explain: Partial<Record<PushState, string>> = {
    unsupported: t('notifications.settings.pushSection.unsupported'),
    'not-configured': t('notifications.settings.pushSection.notConfigured'),
    denied: t('notifications.settings.pushSection.denied'),
    on: t('notifications.settings.pushSection.on'),
    off: t('notifications.settings.pushSection.off'),
  };
  const problemText: Record<Exclude<PushProblem, null>, string> = {
    'not-configured': t('notifications.settings.pushSection.notConfigured'),
    denied: t('notifications.settings.pushSection.denied'),
    failed: t('notifications.settings.pushSection.failed'),
  };
  return (
    <SectionCard title={t('notifications.settings.pushSection.title')}>
      {state === 'loading' ? <p className="text-sm text-muted-foreground">{t('common.loading')}</p> : null}
      {explain[state] ? <p className="text-sm text-muted-foreground">{explain[state]}</p> : null}
      {state === 'off' || state === 'on' ? (
        <div>
          <Button type="button" variant="outline" disabled={busy} onClick={state === 'on' ? onDisable : onEnable}>
            {busy
              ? t('notifications.settings.pushSection.working')
              : state === 'on'
                ? t('notifications.settings.pushSection.disable')
                : t('notifications.settings.pushSection.enable')}
          </Button>
        </div>
      ) : null}
      <FormError message={problem ? problemText[problem] : undefined} />
    </SectionCard>
  );
}
