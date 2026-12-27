import { cn } from '@omni/ui/lib/utils';
import type * as React from 'react';

/**
 * A row of tabs in shadcn's look (spec 0057): a muted pill with the chosen tab raised on it.
 * The keys follow WAI-ARIA: arrows, Home and End move to a tab and choose it, and only the chosen
 * tab is in the tab order. The page keeps which tab is chosen.
 */
export function TabList({
  label,
  className,
  children,
}: {
  /** What the tabs are for, read out by screen readers. */
  label: string;
  className?: string;
  children: React.ReactNode;
}) {
  const move = (e: React.KeyboardEvent<HTMLDivElement>) => {
    const tabs = Array.from(e.currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]:not(:disabled)'));
    const index = tabs.indexOf(e.target as HTMLButtonElement);
    if (index < 0) return;
    const next =
      e.key === 'ArrowRight'
        ? (index + 1) % tabs.length
        : e.key === 'ArrowLeft'
          ? (index + tabs.length - 1) % tabs.length
          : e.key === 'Home'
            ? 0
            : e.key === 'End'
              ? tabs.length - 1
              : -1;
    if (next < 0) return;
    e.preventDefault();
    tabs[next]?.focus();
    tabs[next]?.click();
  };
  return (
    <div
      role="tablist"
      aria-label={label}
      onKeyDown={move}
      data-slot="tabs-list"
      className={cn(
        'inline-flex h-9 w-fit max-w-full items-center gap-0.5 overflow-x-auto rounded-lg bg-muted p-[3px] text-muted-foreground',
        className,
      )}
    >
      {children}
    </div>
  );
}

export function Tab({
  selected,
  onSelect,
  className,
  children,
  ...props
}: Omit<React.ComponentProps<'button'>, 'onClick' | 'type' | 'role'> & {
  selected: boolean;
  onSelect: () => void;
}) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={selected}
      data-state={selected ? 'active' : 'inactive'}
      tabIndex={selected ? 0 : -1}
      onClick={onSelect}
      data-slot="tabs-trigger"
      className={cn(
        'inline-flex h-full shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-md border border-transparent px-3 text-sm font-medium transition-[color,box-shadow] hover:text-foreground focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50 data-[state=active]:bg-background data-[state=active]:text-foreground data-[state=active]:shadow-sm dark:data-[state=active]:border-input dark:data-[state=active]:bg-input/30',
        className,
      )}
      {...props}
    >
      {children}
    </button>
  );
}
