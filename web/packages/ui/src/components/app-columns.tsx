import type * as React from 'react';

/**
 * Layout of the inbox (spec 0006 §9): list, conversation and an optional contact panel.
 * Below `md` one column shows at a time: the list, or the conversation once one is open
 * (`open`, spec 0015).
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
    <div className="flex min-h-0 flex-1">
      <section
        data-slot="list-column"
        className={`${open ? 'hidden' : 'flex'} w-full flex-col md:flex md:w-80 md:shrink-0 md:border-r`}
      >
        {list}
      </section>
      <section
        data-slot="conversation-column"
        className={`${open ? 'flex' : 'hidden'} min-w-0 flex-1 flex-col md:flex`}
      >
        {children}
      </section>
      {panel ? <aside className="hidden w-80 shrink-0 flex-col border-l lg:flex">{panel}</aside> : null}
    </div>
  );
}
