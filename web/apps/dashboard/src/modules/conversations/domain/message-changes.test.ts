import { describe, expect, it } from 'vitest';

import { type ChannelFeatures, canDeleteMessage, canEditMessage, type Message } from './conversation';

// Spec 0055 §3: who may edit or delete a message, and while when.

const ME = 'u1';
const NOW = new Date('2026-12-26T12:00:00Z');
const telegram = { templates: false, edit: true, delete: true, editWindowHours: 48 } as ChannelFeatures;

function msg(over: Partial<Message> = {}): Message {
  return {
    id: 'm1',
    conversationId: 'k1',
    seq: 1,
    direction: 'outgoing',
    kind: 'message',
    body: 'Hola',
    format: 'text',
    senderType: 'user',
    senderId: ME,
    senderLabel: null,
    deliveryStatus: 'delivered',
    failureCode: null,
    contentType: 'text',
    templateName: null,
    attachments: [],
    location: null,
    createdAt: new Date('2026-12-26T11:00:00Z'),
    ...over,
  } as Message;
}

describe('canEditMessage', () => {
  it('lets the author edit a sent text within the window', () => {
    expect(canEditMessage(msg(), ME, telegram, NOW)).toBe(true);
  });

  it('refuses another person, a channel that cannot, and an old message', () => {
    expect(canEditMessage(msg(), 'u2', telegram, NOW)).toBe(false);
    expect(canEditMessage(msg(), ME, { templates: false } as ChannelFeatures, NOW)).toBe(false);
    expect(canEditMessage(msg({ createdAt: new Date('2026-12-23T11:00:00Z') }), ME, telegram, NOW)).toBe(false);
  });

  it('refuses a message still on its way, a template and a deleted one', () => {
    expect(canEditMessage(msg({ deliveryStatus: 'pending' }), ME, telegram, NOW)).toBe(false);
    expect(canEditMessage(msg({ templateName: 'hola' }), ME, telegram, NOW)).toBe(false);
    expect(canEditMessage(msg({ deletedAt: NOW }), ME, telegram, NOW)).toBe(false);
  });

  it('always lets the author edit a note, in any channel', () => {
    const note = msg({ kind: 'note', deliveryStatus: 'none', createdAt: new Date('2026-01-01T00:00:00Z') });
    expect(canEditMessage(note, ME, undefined, NOW)).toBe(true);
    expect(canEditMessage(note, 'u2', undefined, NOW)).toBe(false);
  });

  it('never edits what the contact wrote', () => {
    expect(canEditMessage(msg({ direction: 'incoming', senderType: 'contact' }), ME, telegram, NOW)).toBe(false);
  });
});

describe('canDeleteMessage', () => {
  it('lets the author or an administrator delete a sent message', () => {
    expect(canDeleteMessage(msg(), ME, false, telegram, NOW)).toBe(true);
    expect(canDeleteMessage(msg(), 'u2', false, telegram, NOW)).toBe(false);
    expect(canDeleteMessage(msg(), 'u2', true, telegram, NOW)).toBe(true);
  });

  it('deletes a message that never arrived even after the window', () => {
    const failed = msg({ deliveryStatus: 'failed', createdAt: new Date('2026-01-01T00:00:00Z') });
    expect(canDeleteMessage(failed, ME, false, telegram, NOW)).toBe(true);
    expect(canDeleteMessage(msg({ createdAt: new Date('2026-01-01T00:00:00Z') }), ME, false, telegram, NOW)).toBe(
      false,
    );
  });

  it('never deletes the contact message, nor one on its way', () => {
    expect(canDeleteMessage(msg({ direction: 'incoming', senderType: 'contact' }), ME, true, telegram, NOW)).toBe(
      false,
    );
    expect(canDeleteMessage(msg({ deliveryStatus: 'pending' }), ME, false, telegram, NOW)).toBe(false);
  });
});
