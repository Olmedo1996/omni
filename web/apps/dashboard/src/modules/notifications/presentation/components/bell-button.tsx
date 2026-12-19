import { Button } from '@omni/ui/components/button';
import { BellIcon } from 'lucide-react';

import { badge } from '../../domain/notification';

/** The bell of the sidebar with the unread count (spec 0030 §9). */
export function BellButton({ count, label, onClick }: { count: number; label: string; onClick: () => void }) {
  return (
    <Button
      variant="ghost"
      size="icon"
      className="relative"
      aria-label={label}
      title={label}
      onClick={onClick}
      data-testid="notification-bell"
    >
      <BellIcon aria-hidden="true" />
      {count > 0 ? (
        <span
          aria-hidden="true"
          className="absolute -top-0.5 -right-0.5 min-w-4 rounded-full bg-primary px-1 text-center text-[10px] leading-4 font-semibold text-primary-foreground"
        >
          {badge(count)}
        </span>
      ) : null}
    </Button>
  );
}
