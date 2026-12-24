import { describe, expect, it } from 'vitest';

import { emailDefaults, isEmailAddress, type Message, replySubject } from './conversation';
import { emailFrameDocument } from './email-frame';

const mail = (over: Partial<Message>): Message => ({
  id: 'm',
  conversationId: 'c',
  format: 'text',
  seq: 1,
  direction: 'incoming',
  kind: 'message',
  body: 'hola',
  senderType: 'contact',
  senderId: null,
  senderLabel: null,
  deliveryStatus: 'delivered',
  failureCode: null,
  createdAt: new Date(0),
  contentType: 'text',
  templateName: null,
  templateLanguage: null,
  attachments: [],
  location: null,
  mentionIds: [],
  ...over,
});

const header = {
  subject: 'Pedido 42',
  from: 'ana@cliente.test',
  fromName: 'Ana',
  to: ['soporte@empresa.test'],
  cc: ['jefe@cliente.test'],
  bcc: [],
  autoReply: false,
  bounce: false,
  hasHtml: false,
  hasRemoteImages: false,
  quotePrevious: false,
};

describe('email replies', () => {
  it('answers "Re:" once', () => {
    expect(replySubject('Pedido 42')).toBe('Re: Pedido 42');
    expect(replySubject('RE: Pedido 42')).toBe('RE: Pedido 42');
    expect(replySubject('AW: Bestellung')).toBe('AW: Bestellung');
    expect(replySubject('')).toBe('');
  });

  it('takes the defaults from the contact’s latest mail', () => {
    const list = [
      mail({ seq: 1, email: { ...header, subject: 'Viejo', cc: [] } }),
      mail({ seq: 2, email: header }),
      mail({
        seq: 3,
        direction: 'outgoing',
        senderType: 'user',
        email: { ...header, subject: 'Re: Pedido 42', from: '' },
      }),
    ];
    expect(emailDefaults(list)).toEqual({
      to: 'ana@cliente.test',
      subject: 'Re: Pedido 42',
      cc: ['jefe@cliente.test'],
    });
    expect(emailDefaults([mail({})])).toBeNull();
  });

  it('accepts only one bare address', () => {
    expect(isEmailAddress('jefe@cliente.test')).toBe(true);
    expect(isEmailAddress('Jefe <jefe@cliente.test>')).toBe(false);
    expect(isEmailAddress('a@b')).toBe(false);
    expect(isEmailAddress('a@b.test,c@d.test')).toBe(false);
  });

  it('blocks remote images in the frame until asked', () => {
    const blocked = emailFrameDocument('<p>hola</p>', false);
    expect(blocked).toContain('img-src data: cid:;');
    expect(blocked).toContain("default-src 'none'");
    expect(blocked).toContain('<base target="_blank">');
    expect(emailFrameDocument('<p>hola</p>', true)).toContain('img-src data: cid: https: http:');
  });
});
