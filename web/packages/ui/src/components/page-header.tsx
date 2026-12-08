import type * as React from 'react';

export interface PageHeaderProps {
  title: string;
  description?: React.ReactNode;
}

/** The one `h1` of a page, with an optional line under it. */
export function PageHeader({ title, description }: PageHeaderProps) {
  return (
    <header className="mb-6 flex flex-col gap-1">
      <h1 className="text-xl font-semibold">{title}</h1>
      {description ? <p className="text-muted-foreground">{description}</p> : null}
    </header>
  );
}
