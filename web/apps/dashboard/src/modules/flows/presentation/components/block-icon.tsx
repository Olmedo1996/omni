import {
  BotIcon,
  CircleStopIcon,
  ClockIcon,
  GitBranchIcon,
  ListChecksIcon,
  type LucideIcon,
  MessageSquareIcon,
  PlayIcon,
  TextCursorInputIcon,
  UserRoundIcon,
  ZapIcon,
} from 'lucide-react';

import type { NodeType } from '../../domain/flow';

const ICONS: Record<NodeType, LucideIcon> = {
  start: PlayIcon,
  message: MessageSquareIcon,
  question: ListChecksIcon,
  ask: TextCursorInputIcon,
  condition: GitBranchIcon,
  action: ZapIcon,
  wait: ClockIcon,
  handoff: UserRoundIcon,
  assistant: BotIcon,
  end: CircleStopIcon,
};

/** The icon of a block type, decorative: the block's name says what it is. */
export function BlockIcon({ type, className }: { type: NodeType; className?: string }) {
  const Icon = ICONS[type];
  return <Icon aria-hidden="true" className={className ?? 'size-4'} />;
}
