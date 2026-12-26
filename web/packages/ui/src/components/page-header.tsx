import type * as React from 'react';

export interface PageHeaderProps {
  title: string;
  description?: React.ReactNode;
  /** The page's main action, at the right of the title (spec 0057 §9). */
  actions?: React.ReactNode;
}

/** The one `h1` of a page, with an optional line under it. */
export function PageHeader({ title, description, actions }: PageHeaderProps) {
  return (
    <header className="mb-4 flex flex-wrap items-start gap-3">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <h1 className="text-xl font-semibold">{title}</h1>
        {description ? <p className="text-muted-foreground">{description}</p> : null}
      </div>
      {actions ? <div className="flex shrink-0 items-center gap-2">{actions}</div> : null}
    </header>
  );
}

/**
 * The column of a settings page inside the shell. Spec 0057: it uses the width, up to 1280 px,
 * left aligned, where it was 672 px in the middle. A page that is one long form, like a wizard,
 * keeps a narrower column (`form`).
 */
export function PageContainer({ children, size = 'wide' }: { children: React.ReactNode; size?: 'wide' | 'form' }) {
  const width = size === 'form' ? 'max-w-3xl' : 'max-w-7xl';
  return <div className={`flex w-full ${width} flex-col gap-4 p-4 md:p-6`}>{children}</div>;
}
