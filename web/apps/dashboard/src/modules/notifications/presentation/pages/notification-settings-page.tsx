import { Alert, AlertDescription } from '@omni/ui/components/alert';
import { Button } from '@omni/ui/components/button';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Link } from '@tanstack/react-router';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useCurrentUser } from '@/modules/identity';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import type { Preferences } from '../../domain/notification';
import { PreferencesForm } from '../components/preferences-form';
import { PushSection } from '../components/push-section';
import { usePushSubscription } from '../hooks/push';
import { usePreferences, useSavePreferences } from '../hooks/queries';
import { playTone } from '../hooks/sound';

loadLazyTexts();

/** Settings → Notifications (spec 0030 §9): kinds by medium, browser pushes and the sound. */
export function NotificationSettingsPage() {
  const { t } = useTranslation();
  useDocumentTitle('notifications.settings.title');
  const prefs = usePreferences();
  const save = useSavePreferences();
  const push = usePushSubscription();
  const user = useCurrentUser().data;
  const [draft, setDraft] = useState<Preferences | null>(null);
  useEffect(() => {
    if (prefs.data) setDraft(prefs.data);
  }, [prefs.data]);
  return (
    <PageContainer>
      <PageHeader title={t('notifications.settings.title')} description={t('notifications.settings.description')} />
      {user && !user.emailVerified ? (
        <Alert>
          <AlertDescription>
            {t('notifications.settings.unverified')}{' '}
            <Link to="/settings/profile" className="underline">
              {t('notifications.settings.verify')}
            </Link>
          </AlertDescription>
        </Alert>
      ) : null}
      {prefs.isError ? (
        <div role="alert" className="flex items-center gap-2">
          <p>{t('notifications.settings.loadError')}</p>
          <Button variant="outline" size="sm" onClick={() => void prefs.refetch()}>
            {t('common.retry')}
          </Button>
        </div>
      ) : draft ? (
        <PreferencesForm
          value={draft}
          onChange={(next) => {
            save.reset();
            setDraft(next);
          }}
          onSubmit={() => save.mutate(draft)}
          onTestSound={playTone}
          pending={save.isPending}
          saved={save.isSuccess}
          error={save.isError ? t('notifications.settings.error') : undefined}
        />
      ) : (
        <Skeleton className="h-64" />
      )}
      <PushSection
        state={push.state}
        problem={push.problem}
        busy={push.busy}
        onEnable={() => void push.enable()}
        onDisable={() => void push.disable()}
      />
    </PageContainer>
  );
}
