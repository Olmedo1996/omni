// Texts of the widget. es is the reference; en must have the same keys or it does not compile.

const es = {
  'header.online': 'En línea',
  'header.away': 'Fuera de línea',
  'header.close': 'Cerrar chat',
  'header.menu': 'Más opciones',
  'reply.few_minutes': 'Solemos responder en unos minutos',
  'reply.few_hours': 'Solemos responder en unas horas',
  'reply.one_day': 'Solemos responder en un día',
  'home.start': 'Empezar conversación',
  'home.continue': 'Continuar la conversación',
  'prechat.title': 'Antes de empezar',
  'prechat.name': 'Nombre',
  'prechat.email': 'Email',
  'prechat.phone': 'Teléfono',
  'prechat.optional': '(opcional)',
  'prechat.submit': 'Empezar conversación',
  'prechat.required': 'Este campo es obligatorio',
  'prechat.invalid': 'Revisa este dato',
  'chat.log': 'Mensajes',
  'chat.placeholder': 'Escribe un mensaje…',
  'chat.send': 'Enviar',
  'chat.sending': 'Enviando',
  'chat.failed': 'No enviado',
  'chat.retry': 'Reintentar',
  'chat.typing': '{name} está escribiendo…',
  'chat.agent': 'Agente',
  'chat.you': 'Tú',
  'chat.older': 'Ver mensajes anteriores',
  'chat.empty': '¿En qué podemos ayudarte?',
  'chat.resolved': 'La conversación terminó. Escribe si necesitas algo más.',
  'chat.end': 'Finalizar conversación',
  'chat.endConfirm': '¿Finalizar la conversación?',
  'chat.endYes': 'Finalizar',
  'chat.endNo': 'Cancelar',
  'email.title': 'Déjanos tu email para avisarte cuando respondamos',
  'email.label': 'Tu email',
  'email.save': 'Guardar',
  'email.saved': 'Te avisaremos en {email}',
  'email.skip': 'Ahora no',
  'error.identity': 'No pudimos verificar tu sesión.',
  'error.unavailable': 'El chat no está disponible en este momento.',
  'error.generic': 'Algo salió mal. Inténtalo de nuevo.',
  'error.tooLong': 'El mensaje es demasiado largo.',
} as const;

export type MessageKey = keyof typeof es;

const en: Record<MessageKey, string> = {
  'header.online': 'Online',
  'header.away': 'Offline',
  'header.close': 'Close chat',
  'header.menu': 'More options',
  'reply.few_minutes': 'We usually reply in a few minutes',
  'reply.few_hours': 'We usually reply in a few hours',
  'reply.one_day': 'We usually reply in a day',
  'home.start': 'Start a conversation',
  'home.continue': 'Continue the conversation',
  'prechat.title': 'Before we start',
  'prechat.name': 'Name',
  'prechat.email': 'Email',
  'prechat.phone': 'Phone',
  'prechat.optional': '(optional)',
  'prechat.submit': 'Start a conversation',
  'prechat.required': 'This field is required',
  'prechat.invalid': 'Check this value',
  'chat.log': 'Messages',
  'chat.placeholder': 'Write a message…',
  'chat.send': 'Send',
  'chat.sending': 'Sending',
  'chat.failed': 'Not sent',
  'chat.retry': 'Retry',
  'chat.typing': '{name} is typing…',
  'chat.agent': 'Agent',
  'chat.you': 'You',
  'chat.older': 'See earlier messages',
  'chat.empty': 'How can we help?',
  'chat.resolved': 'The conversation ended. Write if you need anything else.',
  'chat.end': 'End conversation',
  'chat.endConfirm': 'End the conversation?',
  'chat.endYes': 'End',
  'chat.endNo': 'Cancel',
  'email.title': 'Leave your email so we can tell you when we reply',
  'email.label': 'Your email',
  'email.save': 'Save',
  'email.saved': 'We will let you know at {email}',
  'email.skip': 'Not now',
  'error.identity': 'We could not verify your session.',
  'error.unavailable': 'The chat is not available right now.',
  'error.generic': 'Something went wrong. Please try again.',
  'error.tooLong': 'The message is too long.',
};

export type Locale = 'es' | 'en';

/** The supported language closest to a tag such as en-GB, or es. */
export function pickLocale(...tags: (string | undefined)[]): Locale {
  for (const tag of tags) {
    const l = tag?.slice(0, 2).toLowerCase();
    if (l === 'es' || l === 'en') return l;
  }
  return 'es';
}

export function translate(locale: Locale, key: MessageKey, vars?: Record<string, string>): string {
  const text: string = (locale === 'en' ? en : es)[key];
  return vars ? text.replace(/\{(\w+)\}/g, (_, k: string) => vars[k] ?? '') : text;
}
