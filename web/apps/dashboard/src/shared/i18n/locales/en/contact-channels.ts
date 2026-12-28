// A contact's conversations by channel (spec 0065): they load with the contact page; see
// ../../lazy-texts.ts. Merged into `conversations`.
export const contactChannels = {
  contactChannels: {
    title: 'Conversations',
    tabs: 'Channels of the conversations',
    all: 'All',
    tab: '{{channel}} ({{count}})',
    none: 'This contact has no conversations you can see.',
    error: 'Their conversations could not be loaded.',
    channel: {
      whatsapp: 'WhatsApp',
      email: 'Email',
      webchat: 'Web chat',
      telegram: 'Telegram',
      messenger: 'Messenger',
      instagram: 'Instagram',
      simulator: 'Simulator',
      other: 'Other channel',
    },
  },
};
