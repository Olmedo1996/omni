import { Card, CardContent, CardHeader } from '@omni/ui/components/card';
import * as React from 'react';

/**
 * A block of a settings page, named by its heading. On wide screens (spec 0057 §5) the heading and
 * its help sit in a column at the left and the fields beside it, so a wide page keeps fields of a
 * width that reads well.
 */
export function SectionCard({
  title,
  description,
  children,
}: {
  title: string;
  /** A line of help under the heading. */
  description?: React.ReactNode;
  children: React.ReactNode;
}) {
  const id = React.useId();
  return (
    <section aria-labelledby={id}>
      <Card className="xl:grid xl:grid-cols-[16rem_minmax(0,1fr)] xl:gap-6">
        <CardHeader>
          <h2 id={id} className="text-base font-medium">
            {title}
          </h2>
          {description ? <p className="text-muted-foreground">{description}</p> : null}
        </CardHeader>
        <CardContent className="flex max-w-3xl flex-col gap-4">{children}</CardContent>
      </Card>
    </section>
  );
}
