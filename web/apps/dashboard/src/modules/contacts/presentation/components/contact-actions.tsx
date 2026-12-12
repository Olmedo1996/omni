import { Button } from '@omni/ui/components/button';
import { ConfirmDialog } from '@omni/ui/components/confirm-dialog';
import { Label } from '@omni/ui/components/label';
import { Textarea } from '@omni/ui/components/textarea';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

export interface ContactActionsProps {
  blocked: boolean;
  deleted: boolean;
  erased: boolean;
  canBlock: boolean;
  canDelete: boolean;
  canErase: boolean;
  pending: boolean;
  onBlock: (reason: string) => void;
  onUnblock: () => void;
  onDelete: () => void;
  onRestore: () => void;
  onErase: () => void;
}

/** Block, delete, restore and erase, each behind what the person may do and the state of the contact. */
export function ContactActions(props: ContactActionsProps) {
  const { blocked, deleted, erased, pending } = props;
  const { t } = useTranslation();
  const [reason, setReason] = useState('');
  const cancel = t('contacts.actions.cancel');
  return (
    <div className="flex flex-wrap gap-2">
      {props.canBlock && !deleted && !erased ? (
        blocked ? (
          <Button type="button" variant="outline" disabled={pending} onClick={props.onUnblock}>
            {t('contacts.actions.unblock')}
          </Button>
        ) : (
          <ConfirmDialog
            trigger={
              <Button type="button" variant="outline" disabled={pending}>
                {t('contacts.actions.block')}
              </Button>
            }
            title={t('contacts.actions.blockTitle')}
            description={t('contacts.actions.blockDescription')}
            confirmLabel={t('contacts.actions.blockConfirm')}
            cancelLabel={cancel}
            onConfirm={() => {
              props.onBlock(reason);
              setReason('');
            }}
          >
            <div className="flex flex-col gap-2">
              <Label htmlFor="block-reason">{t('contacts.actions.blockReason')}</Label>
              <Textarea id="block-reason" maxLength={500} value={reason} onChange={(e) => setReason(e.target.value)} />
            </div>
          </ConfirmDialog>
        )
      ) : null}
      {props.canDelete && !erased ? (
        deleted ? (
          <Button type="button" variant="outline" disabled={pending} onClick={props.onRestore}>
            {t('contacts.actions.restore')}
          </Button>
        ) : (
          <ConfirmDialog
            trigger={
              <Button type="button" variant="outline" disabled={pending}>
                {t('contacts.actions.delete')}
              </Button>
            }
            title={t('contacts.actions.deleteTitle')}
            description={t('contacts.actions.deleteDescription')}
            confirmLabel={t('contacts.actions.deleteConfirm')}
            cancelLabel={cancel}
            onConfirm={props.onDelete}
          />
        )
      ) : null}
      {props.canErase && !erased ? (
        <ConfirmDialog
          trigger={
            <Button type="button" variant="destructive" disabled={pending}>
              {t('contacts.actions.erase')}
            </Button>
          }
          title={t('contacts.actions.eraseTitle')}
          description={t('contacts.actions.eraseDescription')}
          confirmLabel={t('contacts.actions.eraseConfirm')}
          cancelLabel={cancel}
          onConfirm={props.onErase}
        />
      ) : null}
    </div>
  );
}
