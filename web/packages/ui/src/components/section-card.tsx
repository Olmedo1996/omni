import { Card, CardContent, CardHeader } from '@omni/ui/components/card';
import * as React from 'react';

/** A block of a settings page, named by its heading. */
export function SectionCard({ title, children }: { title: string; children: React.ReactNode }) {
  const id = React.useId();
  return (
    <section aria-labelledby={id}>
      <Card>
        <CardHeader>
          <h2 id={id} className="text-base font-medium">
            {title}
          </h2>
        </CardHeader>
        <CardContent className="flex flex-col gap-4">{children}</CardContent>
      </Card>
    </section>
  );
}
