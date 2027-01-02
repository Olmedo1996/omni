import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError } from '@omni/ui/components/form-alert';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { Link } from '@tanstack/react-router';
import { PlusIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { hasPermission, useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { useCampaigns } from '../hooks/queries';
import { statusVariant, whenText } from '../view-models/labels';

loadLazyTexts();

/** /campaigns (spec 0059 §9): the company's campaigns, newest first. */
export function CampaignsPage() {
  const { t, i18n } = useTranslation();
  useDocumentTitle('campaigns.title');
  const tenant = useActiveTenant().data;
  const canManage = hasPermission(tenant, 'campaigns.manage');
  const list = useCampaigns();
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const fmt = new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' });

  return (
    <PageContainer>
      <PageHeader
        title={t('campaigns.title')}
        description={t('campaigns.description')}
        actions={
          canManage ? (
            <Button asChild>
              <Link to="/sales/campaigns/new">
                <PlusIcon aria-hidden="true" />
                {t('campaigns.new')}
              </Link>
            </Button>
          ) : null
        }
      />
      {list.isPending ? (
        <div className="flex flex-col gap-2">
          <Skeleton className="h-10" />
          <Skeleton className="h-10" />
        </div>
      ) : list.isError ? (
        <FormError message={t('campaigns.loadError')} />
      ) : items.length === 0 ? (
        <Empty>
          <EmptyHeader>
            <EmptyTitle>{t('campaigns.empty')}</EmptyTitle>
            <EmptyDescription>{t('campaigns.emptyHint')}</EmptyDescription>
          </EmptyHeader>
          {canManage ? (
            <Button asChild>
              <Link to="/sales/campaigns/new">{t('campaigns.new')}</Link>
            </Button>
          ) : null}
        </Empty>
      ) : (
        <div className="rounded-xl border">
          <Table>
            <TableCaption className="sr-only">{t('campaigns.title')}</TableCaption>
            <TableHeader>
              <TableRow>
                <TableHead>{t('campaigns.columns.name')}</TableHead>
                <TableHead>{t('campaigns.columns.status')}</TableHead>
                <TableHead>{t('campaigns.columns.when')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((c) => (
                <TableRow key={c.id}>
                  <TableCell className="font-medium">
                    <Link to="/sales/campaigns/$campaignId" params={{ campaignId: c.id }} className="hover:underline">
                      {c.name}
                    </Link>
                  </TableCell>
                  <TableCell>
                    <Badge variant={statusVariant(c.status)}>{t(`campaigns.status.${c.status}`)}</Badge>
                  </TableCell>
                  <TableCell className="text-muted-foreground">{whenText(t, c, fmt)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
      {list.hasNextPage ? (
        <Button
          type="button"
          variant="outline"
          onClick={() => void list.fetchNextPage()}
          disabled={list.isFetchingNextPage}
        >
          {t('campaigns.more')}
        </Button>
      ) : null}
    </PageContainer>
  );
}
