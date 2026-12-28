import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Link, useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';

import { useCan } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { DuplicateList } from '../components/duplicate-list';
import {
  useContactSettings,
  useDismissDuplicate,
  useDuplicates,
  useSaveContactSettings,
} from '../hooks/duplicate-queries';
import { useContactPermissions } from '../hooks/permissions';
import { useDateText } from '../view-models/dates';
import { errorMessage } from '../view-models/messages';

// The texts of possible duplicates (spec 0065) are with the merge texts.
loadLazyTexts();

/** /contacts/duplicates (spec 0065 §6): pairs that share a phone or an email, and the setting. */
export function DuplicatesPage() {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const navigate = useNavigate();
  const dateText = useDateText();
  useDocumentTitle('contactMerge.duplicates.title');
  const can = useContactPermissions();
  const canMerge = can('merge');
  const canSettings = useCan('tenant.update');
  const list = useDuplicates(canMerge);
  const dismiss = useDismissDuplicate();
  const settings = useContactSettings(true);
  const save = useSaveContactSettings();
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const total = list.data?.pages[0]?.total ?? 0;

  return (
    <PageContainer>
      <PageHeader title={t('contactMerge.duplicates.title')} description={t('contactMerge.duplicates.description')} />
      <div>
        <Link to="/contacts" className="text-sm hover:underline">
          {t('contactMerge.duplicates.back')}
        </Link>
      </div>
      {settings.data ? (
        <section
          aria-label={t('contactMerge.duplicates.autoTitle')}
          className="flex flex-col gap-2 rounded-lg border p-4"
        >
          <CheckboxField
            id="contact-auto-merge"
            label={t('contactMerge.duplicates.auto')}
            checked={settings.data.autoMerge}
            disabled={!canSettings || save.isPending}
            onCheckedChange={(on) => settings.data && save.mutate({ autoMerge: on, version: settings.data.version })}
          />
          <p className="text-muted-foreground text-sm">{t('contactMerge.duplicates.autoHint')}</p>
          <FormError message={translate(save.error ? errorMessage(save.error) : undefined)} />
        </section>
      ) : null}
      {!canMerge ? (
        <p className="text-muted-foreground">{t('contactMerge.duplicates.noPermission')}</p>
      ) : list.isError ? (
        <FormError message={translate(errorMessage(list.error))} />
      ) : list.isPending ? (
        <p className="text-muted-foreground">{t('contactMerge.loading')}</p>
      ) : items.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('contactMerge.duplicates.emptyTitle')}</EmptyTitle>
            <EmptyDescription>{t('contactMerge.duplicates.empty')}</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <>
          <p className="text-sm">{t('contactMerge.duplicates.count', { count: total })}</p>
          <FormError message={translate(dismiss.error ? errorMessage(dismiss.error) : undefined)} />
          <DuplicateList
            items={items}
            dateText={dateText}
            pendingId={dismiss.isPending ? (dismiss.variables ?? null) : null}
            onDismiss={(d) => dismiss.mutate(d.id)}
            onReview={(d) =>
              void navigate({
                to: '/contacts/$contactId',
                params: { contactId: d.contacts[0].id },
                search: { mergeWith: d.contacts[1].id },
              })
            }
          />
          {list.hasNextPage ? (
            <div>
              <Button
                type="button"
                variant="outline"
                disabled={list.isFetchingNextPage}
                onClick={() => void list.fetchNextPage()}
              >
                {t('contactMerge.duplicates.more')}
              </Button>
            </div>
          ) : null}
        </>
      )}
    </PageContainer>
  );
}
