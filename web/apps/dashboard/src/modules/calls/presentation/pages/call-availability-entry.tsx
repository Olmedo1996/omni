import { DropdownMenuCheckboxItem, DropdownMenuLabel } from '@omni/ui/components/dropdown-menu';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { useCallAvailability, useSetCallAvailability } from '../hooks/queries';

loadLazyTexts();

/** «Recibir llamadas» in the person's menu (spec 0069 §5): off until they turn it on. */
export function CallAvailabilityEntry() {
  const { t } = useTranslation();
  const current = useCallAvailability();
  const change = useSetCallAvailability();
  if (current.data === undefined) return null;
  const on = change.isPending && change.variables !== undefined ? change.variables : current.data;
  return (
    <>
      <DropdownMenuCheckboxItem
        checked={on}
        disabled={change.isPending}
        onSelect={(e) => e.preventDefault()}
        onCheckedChange={(checked) => change.mutate(checked === true)}
      >
        {t('calls.availability.label')}
      </DropdownMenuCheckboxItem>
      {change.isError ? (
        <DropdownMenuLabel role="alert" className="font-normal text-destructive">
          {t('calls.availability.error')}
        </DropdownMenuLabel>
      ) : null}
    </>
  );
}
