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

/** The column of a settings page inside the shell. */
export function PageContainer({ children }: { children: React.ReactNode }) {
  return <div className="mx-auto flex w-full max-w-2xl flex-col gap-4 p-4">{children}</div>;
}
