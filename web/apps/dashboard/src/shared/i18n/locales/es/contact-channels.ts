// Las conversaciones de un contacto por canal (spec 0065): cargan con la ficha del contacto; ver
// ../../lazy-texts.ts. Se unen a `conversations`.
export const contactChannels = {
  contactChannels: {
    title: 'Conversaciones',
    tabs: 'Canales de las conversaciones',
    all: 'Todas',
    tab: '{{channel}} ({{count}})',
    none: 'Este contacto no tiene conversaciones que puedas ver.',
    error: 'No se pudieron cargar sus conversaciones.',
    channel: {
      whatsapp: 'WhatsApp',
      email: 'Correo',
      webchat: 'Chat web',
      telegram: 'Telegram',
      messenger: 'Messenger',
      instagram: 'Instagram',
      simulator: 'Simulador',
      other: 'Otro canal',
    },
  },
} as const;
