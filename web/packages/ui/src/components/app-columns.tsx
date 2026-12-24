import type * as React from 'react';

/**
 * Layout of the inbox (spec 0006 §9): list, conversation and an optional contact panel.
 * Below `md` one column shows at a time: the list, or the conversation once one is open
 * (`open`, spec 0015). Each column scrolls on its own: the parent gives the height and the
 * columns never grow past it, so a long thread or list scrolls inside its column, not the page.
 * From `md` the columns are panels on the `canvas` gutter (spec 0039 §9).
 */
export function AppColumns({
  list,
  panel,
  open = false,
  children,
}: {
  open?: boolean;
  list: React.ReactNode;
  panel?: React.ReactNode;
  children?: React.ReactNode;
}) {
  return (
    <div className="flex min-h-0 flex-1 gap-2 overflow-hidden md:bg-canvas md:p-2">
      <section
        data-slot="list-column"
        className={`${open ? 'hidden' : 'flex'} min-h-0 w-full flex-col overflow-hidden bg-background md:flex md:w-80 md:shrink-0 md:rounded-lg md:border md:shadow-sm`}
      >
        {list}
      </section>
      <section
        data-slot="conversation-column"
        className={`${open ? 'flex' : 'hidden'} min-h-0 min-w-0 flex-1 flex-col overflow-hidden bg-background md:flex md:rounded-lg md:border md:shadow-sm`}
      >
        {children}
      </section>
      {panel ? (
        <aside className="hidden min-h-0 w-80 shrink-0 flex-col overflow-y-auto rounded-lg border bg-background shadow-sm lg:flex">
          {panel}
        </aside>
      ) : null}
    </div>
  );
}
