import { PageHeader } from '@omni/ui/components/page-header';
import { TEXT_LINK } from '@omni/ui/lib/utils';
import { Link } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useDocumentTitle } from '@/shared/i18n/use-document-title';

export function NotFound() {
  const { t } = useTranslation();
  useDocumentTitle('common.notFound.title');
  return (
    <main className="mx-auto w-full max-w-sm px-4 py-16">
      <PageHeader title={t('common.notFound.title')} description={t('common.notFound.body')} />
      <Link to="/" className={TEXT_LINK}>
        {t('common.notFound.home')}
      </Link>
    </main>
  );
}
