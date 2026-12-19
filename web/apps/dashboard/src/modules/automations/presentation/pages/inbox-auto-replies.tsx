import { Skeleton } from '@omni/ui/components/skeleton';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';
import { useTranslateMessage } from '@/shared/i18n/message';

import { AutoRepliesForm } from '../components/auto-replies-form';
import { useAutoReplies, useSaveAutoReplies } from '../hooks/queries';
import { errorMessage } from '../view-models/messages';

loadLazyTexts();

/** The «Horario» tab of an inbox (spec 0031 §5.7): business hours and automatic replies. Admins only. */
export function InboxAutoReplies({ inboxId }: { inboxId: string }) {
  const { t } = useTranslation();
  const translate = useTranslateMessage();
  const current = useAutoReplies(inboxId);
  const save = useSaveAutoReplies(inboxId);
  const [notice, setNotice] = useState('');
  if (current.isPending) return <Skeleton className="h-40 w-full" />;
  if (current.isError) {
    return (
      <p role="alert" className="text-sm">
        {t('automations.replies.loadError')}
      </p>
    );
  }
  return (
    <section aria-labelledby="auto-replies-title" className="flex flex-col gap-3">
      <h2 id="auto-replies-title" className="text-base font-semibold">
        {t('automations.replies.title')}
      </h2>
      <AutoRepliesForm
        key={current.data.version}
        initial={current.data}
        busy={save.isPending}
        error={save.error ? translate(errorMessage(save.error)) : undefined}
        notice={notice}
        onSubmit={(v) => {
          setNotice('');
          save.mutate(v, { onSuccess: () => setNotice(t('automations.replies.saved')) });
        }}
      />
    </section>
  );
}
