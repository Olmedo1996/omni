import { Button } from '@omni/ui/components/button';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@omni/ui/components/dropdown-menu';
import {
  AlarmClockIcon,
  AtSignIcon,
  BadgeDollarSignIcon,
  EllipsisIcon,
  InboxIcon,
  MessageCircleIcon,
  TimerIcon,
  UserCheckIcon,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';

import type { Notice, Reason } from '../../domain/notification';

const ICONS: Record<Reason, typeof InboxIcon> = {
  assigned: UserCheckIcon,
  new_message: MessageCircleIcon,
  new_conversation: InboxIcon,
  mention: AtSignIcon,
  sla_missed: TimerIcon,
  reminder: AlarmClockIcon,
  order_paid: BadgeDollarSignIcon,
};

/** One notice of the center: what, why, where and when, with a dot when unread. */
export function NoticeRow({
  notice,
  title,
  reason,
  inbox,
  age,
  onOpen,
  onToggleRead,
}: {
  notice: Notice;
  title: string;
  reason: string;
  inbox: string;
  age: string;
  onOpen: () => void;
  onToggleRead: () => void;
}) {
  const { t } = useTranslation();
  const Icon = ICONS[notice.reason];
  return (
    <li
      className="group relative flex items-start gap-3 border-b px-4 py-3 hover:bg-muted/50"
      data-notice-id={notice.id}
    >
      <Icon aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
      <button type="button" onClick={onOpen} className="min-w-0 flex-1 text-left focus-visible:outline-none">
        <span className={notice.read ? 'block truncate' : 'block truncate font-semibold'}>{title}</span>
        <span className="block truncate text-muted-foreground">{reason}</span>
        <span className="block truncate text-xs text-muted-foreground">{inbox ? `${inbox} · ${age}` : age}</span>
        {/* The whole row opens the conversation. */}
        <span className="absolute inset-0" aria-hidden="true" />
      </button>
      {notice.read ? null : (
        <span className="mt-1.5 size-2 shrink-0 rounded-full bg-primary">
          <span className="sr-only">{t('notifications.center.unreadDot')}</span>
        </span>
      )}
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            size="icon-sm"
            className="relative z-10"
            aria-label={t('notifications.center.actions')}
          >
            <EllipsisIcon aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={onToggleRead}>
            {notice.read ? t('notifications.center.markUnread') : t('notifications.center.markRead')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </li>
  );
}
