import { Button } from '@omni/ui/components/button';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { FormError } from '@omni/ui/components/form-alert';
import { TextField } from '@omni/ui/components/text-field';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { LOST_REASON_MAX, LOST_REASONS, type LostReasonKey } from '../../domain/deal';

/**
 * Asked when a deal is lost (spec 0060 §4): a short reason from the list or one written by the
 * person. The reason is kept as words, in the language of who chose it.
 */
export function LostReasonDialog({
  open,
  onOpenChange,
  pending,
  onConfirm,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  pending: boolean;
  onConfirm: (reason: string) => void;
}) {
  const { t } = useTranslation();
  const [choice, setChoice] = useState<LostReasonKey | 'other' | null>(null);
  const [other, setOther] = useState('');
  const [missing, setMissing] = useState(false);

  function confirm() {
    const reason = choice === 'other' ? other.trim() : choice ? t(`deals.lost.reasons.${choice}`) : '';
    if (!reason) {
      setMissing(true);
      return;
    }
    onConfirm(reason.slice(0, LOST_REASON_MAX));
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) {
          setChoice(null);
          setOther('');
          setMissing(false);
        }
        onOpenChange(o);
      }}
    >
      <DialogContent closeLabel={t('deals.lost.cancel')}>
        <DialogTitle>{t('deals.lost.title')}</DialogTitle>
        <DialogDescription>{t('deals.lost.description')}</DialogDescription>
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            confirm();
          }}
        >
          <div className="flex flex-wrap gap-1.5">
            {[...LOST_REASONS, 'other' as const].map((r) => (
              <Button
                key={r}
                type="button"
                size="sm"
                variant={choice === r ? 'secondary' : 'outline'}
                aria-pressed={choice === r}
                onClick={() => {
                  setChoice(r);
                  setMissing(false);
                }}
              >
                {r === 'other' ? t('deals.lost.other') : t(`deals.lost.reasons.${r}`)}
              </Button>
            ))}
          </div>
          {choice === 'other' ? (
            <TextField
              id="deal-lost-reason"
              label={t('deals.lost.otherLabel')}
              value={other}
              maxLength={LOST_REASON_MAX}
              autoFocus
              onChange={(e) => {
                setOther(e.target.value);
                setMissing(false);
              }}
            />
          ) : null}
          {missing ? <FormError message={t('deals.lost.required')} /> : null}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              {t('deals.lost.cancel')}
            </Button>
            <Button type="submit" variant="destructive" disabled={pending}>
              {t('deals.lost.confirm')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}
