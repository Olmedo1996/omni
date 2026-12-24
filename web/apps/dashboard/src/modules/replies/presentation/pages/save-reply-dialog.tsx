import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@omni/ui/components/dialog';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';
import type { ReplyFields, Scope } from '../../domain/reply';
import { ReplyForm } from '../components/reply-form';
import { useSaveReply } from '../hooks/mutations';
import { errorMessage, fieldErrors } from '../view-models/messages';
import { useCanManageShared } from './replies-page';

loadLazyTexts();

/**
 * "Save as canned reply" on a message of the thread (spec 0039 §9): the reply form, starting
 * with the message's text. Shared only for who manages shared replies, as in settings.
 */
export function SaveReplyDialog({
  body,
  open,
  onOpenChange,
  onSaved,
}: {
  body: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSaved: () => void;
}) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const save = useSaveReply();
  const scopes: Scope[] = useCanManageShared() ? ['personal', 'shared'] : ['personal'];
  const submit = (fields: ReplyFields) =>
    save.mutate(
      { id: null, version: 0, fields },
      {
        onSuccess: () => {
          onOpenChange(false);
          onSaved();
        },
      },
    );
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) save.reset();
        onOpenChange(o);
      }}
    >
      <DialogContent closeLabel={t('replies.settings.cancel')}>
        <DialogTitle>{t('replies.settings.new')}</DialogTitle>
        <DialogDescription className="sr-only">{t('replies.settings.description')}</DialogDescription>
        {open ? (
          <ReplyForm
            startBody={body}
            scopes={scopes}
            busy={save.isPending}
            error={save.error ? translate(errorMessage(save.error)) : undefined}
            fieldErrors={Object.fromEntries(Object.entries(fieldErrors(save.error)).map(([k, v]) => [k, translate(v)]))}
            onSubmit={submit}
            onCancel={() => onOpenChange(false)}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  );
}
