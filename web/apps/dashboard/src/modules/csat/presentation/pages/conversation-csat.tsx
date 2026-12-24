import { useTranslation } from 'react-i18next';

import { loadLazyTexts } from '@/shared/i18n/lazy-texts';

import { latestRating } from '../../domain/csat';
import { useConversationCsat } from '../hooks/queries';

loadLazyTexts();

/** The satisfaction of a conversation in its side panel (spec 0042 §6): the newest answer, if any. */
export function ConversationCsat({ conversationId }: { conversationId: string }) {
  const { t } = useTranslation();
  const surveys = useConversationCsat(conversationId);
  const list = surveys.data ?? [];
  if (list.length === 0) return null;
  const rated = latestRating(list);
  return (
    <section aria-labelledby="conversation-csat-title" className="flex flex-col gap-1 px-4 py-3">
      <h3 id="conversation-csat-title" className="font-medium text-muted-foreground text-xs">
        {t('csat.panel.title')}
      </h3>
      {rated?.response ? (
        <>
          <p className="text-sm">
            {t('csat.panel.rated', {
              rating: rated.response.rating,
              label: t(`csat.ratings.r${rated.response.rating}`),
            })}
          </p>
          {rated.response.comment ? (
            <blockquote className="whitespace-pre-wrap border-l-2 pl-2 text-muted-foreground text-sm">
              {rated.response.comment}
            </blockquote>
          ) : null}
        </>
      ) : (
        <p className="text-muted-foreground text-sm">{t('csat.panel.waiting')}</p>
      )}
    </section>
  );
}
