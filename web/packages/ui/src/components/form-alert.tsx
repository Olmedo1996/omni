import { Alert, AlertDescription } from '@omni/ui/components/alert';
import type * as React from 'react';

/** The error of a whole form, announced to screen readers; `children` is what to do about it. */
export function FormError({ message, children }: { message?: string; children?: React.ReactNode }) {
  if (!message) return null;
  return (
    <Alert variant="destructive">
      <AlertDescription>
        <p>{message}</p>
        {children}
      </AlertDescription>
    </Alert>
  );
}

/** Good news, announced politely. */
export function FormStatus({ children }: { children: React.ReactNode }) {
  return (
    <Alert role="status">
      <AlertDescription>{children}</AlertDescription>
    </Alert>
  );
}
