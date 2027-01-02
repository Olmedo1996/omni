import { cn } from '@omni/ui/lib/utils';
import type * as React from 'react';

/**
 * A row of tabs. `line` (spec 0086, the default) underlines the chosen tab, for the tabs of a page
 * or a panel; `segmented` is shadcn's muted pill with the chosen tab raised on it (spec 0057), for
 * a small switch between views.
 * The keys follow WAI-ARIA: arrows, Home and End move to a tab and choose it, and only the chosen
 * tab is in the tab order. The page keeps which tab is chosen.
 */
export function TabList({
  label,
  variant = 'line',
  className,
  children,
}: {
  /** What the tabs are for, read out by screen readers. */
  label: string;
  variant?: 'line' | 'segmented';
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
      data-variant={variant}
      className={cn(
        'group/tabs max-w-full items-center overflow-x-auto text-muted-foreground [scrollbar-width:none]',
        variant === 'line'
          ? 'flex h-9 gap-5 border-b border-border'
          : 'inline-flex h-9 w-fit gap-0.5 rounded-lg bg-muted p-[3px]',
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
        'inline-flex h-full shrink-0 items-center justify-center gap-1.5 whitespace-nowrap border border-transparent text-sm font-medium transition-[color,box-shadow] hover:text-foreground focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-50 data-[state=active]:text-foreground',
        'group-data-[variant=line]/tabs:-mb-px group-data-[variant=line]/tabs:rounded-none group-data-[variant=line]/tabs:border-x-0 group-data-[variant=line]/tabs:border-t-0 group-data-[variant=line]/tabs:border-b-2 group-data-[variant=line]/tabs:px-0 group-data-[variant=line]/tabs:data-[state=active]:border-b-primary',
        'group-data-[variant=segmented]/tabs:rounded-md group-data-[variant=segmented]/tabs:px-3 group-data-[variant=segmented]/tabs:data-[state=active]:bg-background group-data-[variant=segmented]/tabs:data-[state=active]:shadow-sm dark:group-data-[variant=segmented]/tabs:data-[state=active]:border-input dark:group-data-[variant=segmented]/tabs:data-[state=active]:bg-input/30',
        className,
      )}
      {...props}
    >
      {children}
    </button>
  );
}
