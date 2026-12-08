import { Alert, AlertDescription } from '@omni/ui/components/alert';
import type { ReactNode } from 'react';

import { type Message, useTranslateMessage } from '@/shared/i18n/message';

/** The error of a whole form, announced to screen readers; `children` is what to do about it. */
export function FormError({ message, children }: { message?: Message; children?: ReactNode }) {
  const translate = useTranslateMessage();
  if (!message) return null;
  return (
    <Alert variant="destructive">
      <AlertDescription>
        <p>{translate(message)}</p>
        {children}
      </AlertDescription>
    </Alert>
  );
}

/** Good news, announced politely. */
export function FormStatus({ children }: { children: ReactNode }) {
  return (
    <Alert role="status">
      <AlertDescription>{children}</AlertDescription>
    </Alert>
  );
}
