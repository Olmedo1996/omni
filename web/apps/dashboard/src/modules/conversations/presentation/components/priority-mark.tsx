import { useTranslation } from 'react-i18next';

import type { Priority } from '../../domain/conversation';
import { cx } from '../view-models/classes';

const LEVEL: Record<Priority, number> = { none: 0, low: 1, medium: 2, high: 3, urgent: 4 };
const COLOR: Record<Priority, string> = {
  none: '',
  low: 'bg-muted-foreground',
  medium: 'bg-amber-500',
  high: 'bg-orange-500',
  urgent: 'bg-destructive',
};

/** Four small bars filled up to the level, like the priority column of a help desk. None shows nothing. */
export function PriorityMark({ priority }: { priority: Priority }) {
  const { t } = useTranslation();
  if (priority === 'none') return null;
  const label = t(`conversations.priority.${priority}`);
  return (
    <span
      role="img"
      aria-label={t('conversations.priority.label', { priority: label })}
      className="flex items-end gap-px"
    >
      {[1, 2, 3, 4].map((n) => (
        <span
          key={n}
          aria-hidden="true"
          className={cx('w-0.5 rounded-full', n <= LEVEL[priority] ? COLOR[priority] : 'bg-border')}
          style={{ height: 3 + n * 2 }}
        />
      ))}
    </span>
  );
}
