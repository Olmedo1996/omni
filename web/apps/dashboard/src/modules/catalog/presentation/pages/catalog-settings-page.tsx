import { Badge } from '@omni/ui/components/badge';
import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@omni/ui/components/empty';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Input } from '@omni/ui/components/input';
import { PageContainer, PageHeader } from '@omni/ui/components/page-header';
import { SectionCard } from '@omni/ui/components/section-card';
import { SelectField } from '@omni/ui/components/select-field';
import { Skeleton } from '@omni/ui/components/skeleton';
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@omni/ui/components/table';
import { PlusIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { hasPermission, useActiveTenant } from '@/modules/tenancy';
import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useDocumentTitle } from '@/shared/i18n/use-document-title';

import { CURRENCIES, formatMoney, LINK_HOURS, type Product, validLinkHours } from '../../domain/catalog';
import { useCatalogSettings, useProducts, useSaveCurrency, useSaveLinkHours } from '../hooks/queries';
import { PaymentProvidersCard } from './payment-providers-card';
import { ProductSheet } from './product-sheet';

loadLazyTexts();

/**
 * Settings → Ventas → Catálogo (spec 0067 §9): the company's currency on top, then its products
 * with a search, each opening its side panel, and «Nuevo producto». For who has catalog.manage.
 */
export function CatalogSettingsPage() {
  const { t, i18n } = useTranslation();
  useDocumentTitle('catalog.settings.title');
  const tenant = useActiveTenant().data;
  const canManage = hasPermission(tenant, 'catalog.manage');
  const settings = useCatalogSettings();
  const [q, setQ] = useState('');
  const [inactive, setInactive] = useState(false);
  const products = useProducts(q, inactive ? null : true);
  const [open, setOpen] = useState<{ product: Product | null } | null>(null);
  const currency = settings.data?.currency ?? 'ARS';
  const list = products.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <PageContainer>
      <PageHeader
        title={t('catalog.settings.title')}
        description={t('catalog.settings.description')}
        actions={
          canManage ? (
            <Button type="button" onClick={() => setOpen({ product: null })}>
              <PlusIcon aria-hidden="true" />
              {t('catalog.settings.newProduct')}
            </Button>
          ) : null
        }
      />
      {settings.isPending ? (
        <Skeleton className="h-40" />
      ) : settings.isError ? (
        <FormError message={t('catalog.settings.loadError')} />
      ) : (
        <div className="flex flex-col gap-4">
          {settings.data ? (
            // Not keyed by the version: a save would remount the card and lose its notice.
            <CurrencyCard currency={currency} version={settings.data.version} canManage={canManage} />
          ) : null}
          <PaymentProvidersCard canManage={canManage} />
          {settings.data ? (
            <LinkHoursCard
              currency={currency}
              hours={settings.data.linkHours}
              version={settings.data.version}
              canManage={canManage}
            />
          ) : null}
          <div className="flex flex-wrap items-center gap-3">
            <Input
              type="search"
              aria-label={t('catalog.settings.search')}
              placeholder={t('catalog.settings.searchPlaceholder')}
              value={q}
              onChange={(e) => setQ(e.target.value)}
              className="w-72"
            />
            <CheckboxField
              id="catalog-inactive"
              label={t('catalog.settings.showInactive')}
              checked={inactive}
              onCheckedChange={setInactive}
            />
          </div>
          {products.isPending ? (
            <Skeleton className="h-40" />
          ) : products.isError ? (
            <div className="flex flex-col items-start gap-2">
              <FormError message={t('catalog.settings.loadError')} />
              <Button type="button" size="sm" variant="outline" onClick={() => void products.refetch()}>
                {t('common.retry')}
              </Button>
            </div>
          ) : list.length === 0 ? (
            <Empty>
              <EmptyHeader>
                <EmptyTitle>{q.trim() ? t('catalog.settings.noResults') : t('catalog.settings.empty')}</EmptyTitle>
                {q.trim() || !canManage ? null : <EmptyDescription>{t('catalog.settings.emptyHint')}</EmptyDescription>}
              </EmptyHeader>
            </Empty>
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('catalog.settings.columns.name')}</TableHead>
                  <TableHead>{t('catalog.settings.columns.sku')}</TableHead>
                  <TableHead className="text-right">{t('catalog.settings.columns.price')}</TableHead>
                  <TableHead>{t('catalog.settings.columns.status')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {list.map((p) => (
                  <TableRow key={p.id} data-testid="product-row">
                    <TableCell>
                      {canManage ? (
                        <button
                          type="button"
                          onClick={() => setOpen({ product: p })}
                          className="text-left font-medium underline-offset-4 outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50"
                        >
                          {p.name}
                        </button>
                      ) : (
                        <span className="font-medium">{p.name}</span>
                      )}
                    </TableCell>
                    <TableCell className="text-muted-foreground">{p.sku ?? ''}</TableCell>
                    <TableCell className="text-right tabular-nums">
                      {formatMoney(p.priceMinor, currency, i18n.language)}
                    </TableCell>
                    <TableCell>
                      <Badge variant={p.active ? 'secondary' : 'outline'}>
                        {p.active ? t('catalog.settings.active') : t('catalog.settings.inactive')}
                      </Badge>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
          {products.hasNextPage ? (
            <Button
              type="button"
              variant="outline"
              className="self-start"
              disabled={products.isFetchingNextPage}
              onClick={() => void products.fetchNextPage()}
            >
              {t('catalog.settings.more')}
            </Button>
          ) : null}
        </div>
      )}
      <ProductSheet
        open={open !== null}
        product={open?.product ?? null}
        currency={currency}
        onClose={() => setOpen(null)}
        onSaved={(product) => setOpen({ product })}
      />
    </PageContainer>
  );
}

function CurrencyCard({ currency, version, canManage }: { currency: string; version: number; canManage: boolean }) {
  const { t } = useTranslation();
  const save = useSaveCurrency();
  const [value, setValue] = useState(currency);
  const [saved, setSaved] = useState(false);
  const options = (CURRENCIES.some((c) => c === currency) ? CURRENCIES : [currency, ...CURRENCIES]).map((c) => ({
    value: c,
    label: c,
  }));
  return (
    <SectionCard title={t('catalog.settings.currency')} description={t('catalog.settings.currencyHint')}>
      <div className="flex flex-wrap items-end gap-3">
        <div className="w-48">
          <SelectField
            id="catalog-currency"
            label={t('catalog.settings.currency')}
            value={value}
            disabled={!canManage}
            onValueChange={(v) => {
              setValue(v);
              setSaved(false);
            }}
            options={options}
          />
        </div>
        {canManage ? (
          <Button
            type="button"
            variant="outline"
            disabled={save.isPending || value === currency}
            onClick={() => save.mutate({ currency: value, version }, { onSuccess: () => setSaved(true) })}
          >
            {t('catalog.settings.saveCurrency')}
          </Button>
        ) : null}
      </div>
      {save.isError ? <FormError message={t('catalog.settings.currencyError')} /> : null}
      {saved ? <FormStatus>{t('catalog.settings.currencySaved')}</FormStatus> : null}
      {canManage ? null : <p className="text-muted-foreground text-sm">{t('catalog.settings.readOnly')}</p>}
    </SectionCard>
  );
}

/** How long a provider's payment link takes payments before the order expires (spec 0078). */
function LinkHoursCard({
  currency,
  hours,
  version,
  canManage,
}: {
  currency: string;
  hours: number;
  version: number;
  canManage: boolean;
}) {
  const { t } = useTranslation();
  const save = useSaveLinkHours();
  const [value, setValue] = useState(String(hours));
  const [saved, setSaved] = useState(false);
  const n = Number(value);
  const valid = validLinkHours(n);
  return (
    <SectionCard title={t('catalog.settings.linkHours')} description={t('catalog.settings.linkHoursHint')}>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex w-48 flex-col gap-1 text-sm" htmlFor="catalog-link-hours">
          {t('catalog.settings.linkHoursLabel')}
          <Input
            id="catalog-link-hours"
            type="number"
            inputMode="numeric"
            min={LINK_HOURS.min}
            max={LINK_HOURS.max}
            value={value}
            disabled={!canManage}
            aria-invalid={!valid}
            onChange={(e) => {
              setValue(e.target.value);
              setSaved(false);
            }}
          />
        </label>
        {canManage ? (
          <Button
            type="button"
            variant="outline"
            disabled={save.isPending || !valid || n === hours}
            onClick={() => save.mutate({ currency, version, hours: n }, { onSuccess: () => setSaved(true) })}
          >
            {t('catalog.settings.saveLinkHours')}
          </Button>
        ) : null}
      </div>
      {valid ? null : <p className="text-destructive text-sm">{t('catalog.settings.linkHoursInvalid', LINK_HOURS)}</p>}
      {save.isError ? <FormError message={t('catalog.settings.linkHoursError')} /> : null}
      {saved ? <FormStatus>{t('catalog.settings.linkHoursSaved')}</FormStatus> : null}
    </SectionCard>
  );
}
