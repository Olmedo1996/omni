import { Button } from '@omni/ui/components/button';
import { CheckboxField } from '@omni/ui/components/checkbox-field';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Field, FieldLabel } from '@omni/ui/components/field';
import { FormError, FormStatus } from '@omni/ui/components/form-alert';
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from '@omni/ui/components/sheet';
import { TextField } from '@omni/ui/components/text-field';
import { Textarea } from '@omni/ui/components/textarea';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { moneyInput, type Product, parseMoney } from '../../domain/catalog';
import { useDeleteProduct, useSaveProduct } from '../hooks/queries';
import { productError } from '../view-models';

/**
 * The side panel of a product (spec 0067 §9): name, code, description, price and whether new
 * orders may take it, in the form grid; delete asks first. `product` null is a new one.
 */
export function ProductSheet({
  open,
  product,
  currency,
  onClose,
  onSaved,
}: {
  open: boolean;
  product: Product | null;
  currency: string;
  onClose: () => void;
  /** A change was saved: the panel goes on with the product's new version. */
  onSaved: (p: Product) => void;
}) {
  const { t } = useTranslation();
  return (
    <Sheet open={open} onOpenChange={(o) => (o ? null : onClose())}>
      <SheetContent side="right" closeLabel={t('catalog.product.close')} className="w-full overflow-y-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{product ? t('catalog.product.editTitle') : t('catalog.product.newTitle')}</SheetTitle>
          <SheetDescription>{t('catalog.product.description')}</SheetDescription>
        </SheetHeader>
        {open ? (
          <ProductForm
            key={product?.id ?? 'new'}
            product={product}
            currency={currency}
            onDone={onClose}
            onSaved={onSaved}
          />
        ) : null}
      </SheetContent>
    </Sheet>
  );
}

function ProductForm({
  product,
  currency,
  onDone,
  onSaved,
}: {
  product: Product | null;
  currency: string;
  onDone: () => void;
  onSaved: (p: Product) => void;
}) {
  const { t, i18n } = useTranslation();
  const save = useSaveProduct();
  const remove = useDeleteProduct();
  const [name, setName] = useState(product?.name ?? '');
  const [sku, setSku] = useState(product?.sku ?? '');
  const [text, setText] = useState(product?.description ?? '');
  const [price, setPrice] = useState(product ? moneyInput(product.priceMinor, currency, i18n.language) : '');
  const [active, setActive] = useState(product?.active ?? true);
  const [problems, setProblems] = useState<Record<string, string>>({});
  const [saved, setSaved] = useState(false);
  const failure = save.error ?? remove.error;
  const server = failure ? productError(t, failure) : null;
  const err = (f: string) => problems[f] ?? (server?.field === f ? server.message : undefined);
  const touch = () => setSaved(false);

  function submit() {
    const minor = parseMoney(price, currency);
    const p: Record<string, string> = {};
    if (name.trim() === '') p.name = t('catalog.product.errors.required');
    if (minor === null) p.price = t('catalog.product.errors.price');
    setProblems(p);
    if (Object.keys(p).length > 0 || minor === null) return;
    save.mutate(
      { product, fields: { name, sku, description: text, priceMinor: minor, active } },
      {
        onSuccess: (p) => {
          if (!product) return onDone();
          onSaved(p);
          setSaved(true);
        },
      },
    );
  }

  return (
    <form
      noValidate
      className="flex flex-col gap-4 px-4 pb-6"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="sm:col-span-2">
          <TextField
            id="product-name"
            label={t('catalog.product.name')}
            value={name}
            maxLength={120}
            onChange={(e) => {
              setName(e.target.value);
              touch();
            }}
            error={err('name')}
          />
        </div>
        <TextField
          id="product-sku"
          label={t('catalog.product.sku')}
          hint={t('catalog.product.skuHint')}
          value={sku}
          maxLength={60}
          onChange={(e) => {
            setSku(e.target.value);
            touch();
          }}
          error={err('sku')}
        />
        <TextField
          id="product-price"
          label={t('catalog.product.price')}
          hint={t('catalog.product.priceHint', { currency })}
          inputMode="decimal"
          value={price}
          onChange={(e) => {
            setPrice(e.target.value);
            touch();
          }}
          error={err('price')}
        />
        <Field className="sm:col-span-2">
          <FieldLabel htmlFor="product-text">{t('catalog.product.text')}</FieldLabel>
          <Textarea
            id="product-text"
            rows={3}
            maxLength={1000}
            value={text}
            onChange={(e) => {
              setText(e.target.value);
              touch();
            }}
          />
        </Field>
        <div className="sm:col-span-2">
          <CheckboxField
            id="product-active"
            label={t('catalog.product.activeLabel')}
            checked={active}
            onCheckedChange={(v) => {
              setActive(v);
              touch();
            }}
          />
        </div>
      </div>
      {server && !server.field ? <FormError message={server.message} /> : null}
      {saved ? <FormStatus>{t('catalog.product.saved')}</FormStatus> : null}
      <div className="flex flex-wrap items-center gap-2">
        <Button type="submit" disabled={save.isPending}>
          {product ? t('catalog.product.save') : t('catalog.product.create')}
        </Button>
        {product ? (
          <ConfirmDialog
            trigger={
              <Button type="button" variant="outline" disabled={remove.isPending}>
                {t('catalog.product.delete')}
              </Button>
            }
            title={t('catalog.product.deleteTitle', { name: product.name })}
            description={t('catalog.product.deleteBody')}
            confirmLabel={t('catalog.product.delete')}
            cancelLabel={t('catalog.product.cancel')}
            onConfirm={() => remove.mutate(product, { onSuccess: onDone })}
          />
        ) : null}
      </div>
    </form>
  );
}
