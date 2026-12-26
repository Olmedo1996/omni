import {
  CameraIcon,
  FlaskConicalIcon,
  type LucideIcon,
  MailIcon,
  MessageCircleIcon,
  MessagesSquareIcon,
  PhoneIcon,
  PlugIcon,
  SendIcon,
} from 'lucide-react';

import { cx as cn } from '../view-models/classes';

/** The badge of each channel: its colour and a glyph (spec 0030 §9.2, like libredesk). */
const CHANNELS: Record<string, { icon: LucideIcon; className: string }> = {
  whatsapp: { icon: PhoneIcon, className: 'bg-[#25D366] text-white' },
  telegram: { icon: SendIcon, className: 'bg-[#229ED9] text-white' },
  messenger: { icon: MessagesSquareIcon, className: 'bg-[#0866FF] text-white' },
  instagram: { icon: CameraIcon, className: 'bg-[#E1306C] text-white' },
  webchat: { icon: MessageCircleIcon, className: 'bg-primary text-primary-foreground' },
  email: { icon: MailIcon, className: 'bg-amber-500 text-white' },
  simulator: { icon: FlaskConicalIcon, className: 'bg-muted-foreground text-background' },
};

/**
 * A small round mark of the conversation's channel, named by the inbox: the name is what people
 * know the channel by, and it shows on hover.
 */
export function ChannelIcon({ provider, label }: { provider: string | undefined; label: string }) {
  const channel = (provider && CHANNELS[provider]) || { icon: PlugIcon, className: 'bg-muted text-muted-foreground' };
  const Icon = channel.icon;
  return (
    <span
      role="img"
      aria-label={label}
      title={label}
      className={cn('inline-flex size-4 shrink-0 items-center justify-center rounded-full', channel.className)}
    >
      <Icon className="size-2.5" aria-hidden="true" strokeWidth={2.5} />
    </span>
  );
}
