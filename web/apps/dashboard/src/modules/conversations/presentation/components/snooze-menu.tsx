import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import { TextField } from '@omni/ui/components/text-field';
import { AlarmClockOffIcon, ChevronDownIcon } from 'lucide-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { fromLocalInput, QUICK_TIMES, quickTime, toLocalInput } from '@/shared/time/quick-times';

const YEAR = 365 * 86_400_000;

/**
 * «Posponer» (spec 0052 §9): quick times, until the customer replies, or a date and time. When the
 * conversation is snoozed it also offers to open it again now.
 */
export function SnoozeMenu({
  snoozed,
  disabled,
  onSnooze,
  onUnsnooze,
  now = () => new Date(),
}: {
  snoozed: boolean;
  disabled?: boolean;
  onSnooze: (until: Date | null) => void;
  onUnsnooze: () => void;
  now?: () => Date;
}) {
  const { t } = useTranslation();
  const [custom, setCustom] = useState(false);
  const [value, setValue] = useState('');
  const [invalid, setInvalid] = useState(false);

  function openCustom() {
    setValue(toLocalInput(quickTime('tomorrow9', now())));
    setInvalid(false);
    setCustom(true);
  }

  function saveCustom() {
    const at = fromLocalInput(value);
    const n = now().getTime();
    if (!at || at.getTime() <= n || at.getTime() > n + YEAR) {
      setInvalid(true);
      return;
    }
    setCustom(false);
    onSnooze(at);
  }

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button type="button" size="sm" variant="outline" disabled={disabled}>
            {t('conversations.snooze.menu')}
            <ChevronDownIcon aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {QUICK_TIMES.map((q) => (
            <DropdownMenuItem key={q} onSelect={() => onSnooze(quickTime(q, now()))}>
              {t(`conversations.snooze.${q}`)}
            </DropdownMenuItem>
          ))}
          <DropdownMenuItem onSelect={() => onSnooze(null)}>{t('conversations.snooze.untilReply')}</DropdownMenuItem>
          <DropdownMenuItem onSelect={openCustom}>{t('conversations.snooze.custom')}</DropdownMenuItem>
          {snoozed ? (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem onSelect={onUnsnooze}>
                <AlarmClockOffIcon aria-hidden="true" />
                {t('conversations.snooze.unsnooze')}
              </DropdownMenuItem>
            </>
          ) : null}
        </DropdownMenuContent>
      </DropdownMenu>
      <Dialog open={custom} onOpenChange={setCustom}>
        <DialogContent closeLabel={t('conversations.snooze.close')}>
          <DialogTitle>{t('conversations.snooze.customTitle')}</DialogTitle>
          <DialogDescription>{t('conversations.snooze.customDescription')}</DialogDescription>
          <form
            className="flex flex-col gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              saveCustom();
            }}
          >
            <TextField
              id="snooze-until"
              type="datetime-local"
              label={t('conversations.snooze.when')}
              value={value}
              onChange={(e) => {
                setValue(e.target.value);
                setInvalid(false);
              }}
              error={invalid ? t('conversations.snooze.invalid') : undefined}
            />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" onClick={() => setCustom(false)}>
                {t('conversations.snooze.cancel')}
              </Button>
              <Button type="submit">{t('conversations.snooze.save')}</Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
