import { type ComponentProps, lazy, Suspense } from 'react';

// The pieces other modules render, loaded when first shown so they stay out of the initial
// load (ADR-0023).
const Section = lazy(() =>
  import('./pages/contact-conversations-section').then((m) => ({ default: m.ContactConversationsSection })),
);

/** A contact's conversations by channel (spec 0065), for the contact page. */
export function ContactConversationsSection(props: ComponentProps<typeof Section>) {
  return (
    <Suspense fallback={null}>
      <Section {...props} />
    </Suspense>
  );
}
