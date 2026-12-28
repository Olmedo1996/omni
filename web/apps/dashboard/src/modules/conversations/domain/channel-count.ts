// The channels of a contact's conversations (spec 0065). Plain data.

/** How many conversations of a contact one channel (the provider of their inbox) holds. */
export interface ChannelCount {
  channel: string;
  count: number;
}
