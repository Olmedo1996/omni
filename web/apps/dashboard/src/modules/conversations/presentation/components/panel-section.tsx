import { ChevronRightIcon } from 'lucide-react';
import type { ReactNode } from 'react';

/**
 * A foldable section of the contact panel (spec 0039 §9). The page says whether it is open and
 * remembers the change; the section stays a named region either way.
 */
export function PanelSection({
  title,
  open,
  onOpenChange,
  children,
  aside,
}: {
  title: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  children: ReactNode;
  /** A count or a hint next to the title, visible while folded. */
  aside?: ReactNode;
}) {
  return (
    <section aria-label={title} className="text-sm">
      <details open={open} onToggle={(e) => onOpenChange(e.currentTarget.open)} className="group">
        <summary className="flex cursor-pointer list-none items-center gap-1 px-4 py-3 font-semibold hover:bg-muted/50 [&::-webkit-details-marker]:hidden">
          <ChevronRightIcon
            className="size-4 shrink-0 transition-transform group-open:rotate-90 motion-reduce:transition-none"
            aria-hidden="true"
          />
          <h3 className="min-w-0 flex-1 truncate text-sm font-semibold">{title}</h3>
          {aside}
        </summary>
        <div className="flex flex-col gap-3 px-4 pb-4">{children}</div>
      </details>
    </section>
  );
}
