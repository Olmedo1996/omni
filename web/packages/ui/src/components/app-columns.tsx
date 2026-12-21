import type * as React from 'react';

/**
 * Layout of the inbox (spec 0006 §9): list, conversation and an optional contact panel.
 * Below `md` one column shows at a time: the list, or the conversation once one is open
 * (`open`, spec 0015). Each column scrolls on its own: the parent gives the height and the
 * columns never grow past it, so a long thread or list scrolls inside its column, not the page.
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
    <div className="flex min-h-0 flex-1 overflow-hidden">
      <section
        data-slot="list-column"
        className={`${open ? 'hidden' : 'flex'} min-h-0 w-full flex-col md:flex md:w-80 md:shrink-0 md:border-r`}
      >
        {list}
      </section>
      <section
        data-slot="conversation-column"
        className={`${open ? 'flex' : 'hidden'} min-h-0 min-w-0 flex-1 flex-col md:flex`}
      >
        {children}
      </section>
      {panel ? (
        <aside className="hidden min-h-0 w-80 shrink-0 flex-col overflow-y-auto border-l lg:flex">{panel}</aside>
      ) : null}
    </div>
  );
}
