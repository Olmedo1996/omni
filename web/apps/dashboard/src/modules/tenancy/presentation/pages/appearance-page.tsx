import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';
import { useTheme } from '@/shared/preferences/theme';

import { VersionConflictError } from '../../domain/errors';
import { AppearanceForm } from '../components/appearance-form';
import { useSetAppearanceImage, useUpdateAppearance } from '../hooks/mutations';
import { useAppearance, useCan } from '../hooks/queries';
import { errorMessage } from '../view-models/messages';

loadLazyTexts();

function prefersDark(theme: string): boolean {
  if (theme === 'dark') return true;
  if (theme === 'light') return false;
  return typeof window !== 'undefined' && window.matchMedia?.('(prefers-color-scheme: dark)').matches === true;
}

/** /settings/appearance (spec 0057 §4): the company's colour, corners and text size. */
export function AppearancePage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const query = useAppearance();
  const update = useUpdateAppearance();
  const image = useSetAppearanceImage();
  const canEdit = useCan('tenant.update');
  const [theme] = useTheme();
  useDocumentTitle('appearance.title');
  return (
    <PageContainer>
      <PageHeader title={t('appearance.title')} description={t('appearance.description')} />
      {!canEdit ? (
        <p className="text-muted-foreground">{t('tenancy.settings.adminOnly')}</p>
      ) : query.data ? (
        <AppearanceForm
          // A new version (saved here or reloaded) starts the form from it.
          key={query.data.version}
          appearance={query.data}
          dark={prefersDark(theme)}
          pending={update.isPending}
          saved={update.isSuccess}
          error={update.error ? errorMessage(update.error) : undefined}
          conflict={update.error instanceof VersionConflictError}
          onSubmit={(look) => {
            if (query.data) update.mutate({ look, version: query.data.version });
          }}
          onReload={() => {
            update.reset();
            void query.refetch();
          }}
          imagePending={image.isPending ? (image.variables?.kind ?? null) : null}
          imageError={image.error ? errorMessage(image.error) : undefined}
          onImage={(kind, file) => image.mutate({ kind, file })}
        />
      ) : query.isError ? (
        <FormError message={translate(errorMessage(query.error))} />
      ) : (
        <p role="status">{t('common.loading')}</p>
      )}
    </PageContainer>
  );
}
