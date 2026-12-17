import type { PublicConfig, Session, VisitorState } from '../shared/protocol';

export const config: PublicConfig = {
  inbox_name: 'Acme',
  color: '#1f6feb',
  welcome_title: 'Hola',
  welcome_tagline: 'Te respondemos enseguida',
  reply_time: 'few_minutes',
  position: 'right',
  locale: 'es',
  prechat: { enabled: false, message: '', name: 'optional', email: 'required', phone: 'off' },
  email_collect: true,
  end_conversation: true,
  hmac_required: false,
  online: true,
  agents: [{ id: 'a1', name: 'Ana' }],
};

export const visitor: VisitorState = {
  id: 'v1',
  verified: false,
  has_name: false,
  has_email: false,
  has_phone: false,
  has_conversation: false,
};

export const session: Session = { token: 'tok-1', widget_url: 'https://widget.example.test', config, visitor };
