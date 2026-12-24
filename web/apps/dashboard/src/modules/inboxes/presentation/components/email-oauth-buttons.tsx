import { Button } from '@omni/ui/components/button';
import { useTranslation } from 'react-i18next';

import type { EmailOAuthProvider } from '../../domain/email';

export interface EmailOAuthButtonsProps {
  /** The providers the installation offers; nothing is shown without any. */
  providers: readonly EmailOAuthProvider[];
  /** The provider whose sign-in is starting, if any. */
  pending?: EmailOAuthProvider;
  onConnect: (provider: EmailOAuthProvider) => void;
}

/** "Connect with Google / Microsoft" above the mailbox form (spec 0044 §9). */
export function EmailOAuthButtons({ providers, pending, onConnect }: EmailOAuthButtonsProps) {
  const { t } = useTranslation();
  if (providers.length === 0) return null;
  return (
    <div className="flex flex-col gap-3">
      <p className="text-muted-foreground text-sm">{t('inboxes.oauth.intro')}</p>
      <div className="flex flex-wrap gap-2">
        {providers.map((p) => (
          <Button key={p} type="button" variant="outline" disabled={pending !== undefined} onClick={() => onConnect(p)}>
            {pending === p ? t('inboxes.oauth.opening') : t(`inboxes.oauth.connect.${p}`)}
          </Button>
        ))}
      </div>
      <p className="text-muted-foreground text-sm">{t('inboxes.oauth.orPassword')}</p>
    </div>
  );
}
