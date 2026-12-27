import type * as React from 'react';

/** A numbered step of a form, as libredesk's sections: number, title, a line of help, fields. Props only. */
export function StepSection({
  number,
  title,
  hint,
  children,
}: {
  number: number;
  title: string;
  hint: string;
  children: React.ReactNode;
}) {
  const id = `step-${number}`;
  return (
    <section aria-labelledby={id} className="rounded-xl border bg-card p-4 sm:p-6">
      <header className="mb-4 flex items-start gap-3">
        <span
          aria-hidden="true"
          className="flex size-7 shrink-0 items-center justify-center rounded-full bg-primary/10 text-sm font-semibold text-primary"
        >
          {number}
        </span>
        <div className="flex flex-col gap-0.5">
          <h2 id={id} className="font-semibold">
            {title}
          </h2>
          <p className="text-sm text-muted-foreground">{hint}</p>
        </div>
      </header>
      <div className="flex flex-col gap-5">{children}</div>
    </section>
  );
}
