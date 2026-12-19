import { describe, expect, it } from 'vitest';

import { inboxes as en } from '@/shared/i18n/locales/en/inboxes';
import { inboxes as es } from '@/shared/i18n/locales/es/inboxes';

// Every channel the backend can register, with the fields it asks for. A channel spec adds its
// line here and in both languages: otherwise this fails (spec 0008 §9).
const KNOWN_PROVIDERS: Record<string, string[]> = { dev_fake: ['account', 'token'] };

describe('provider texts', () => {
  it.each([
    ['es', es],
    ['en', en],
  ] as const)('%s names every known channel and each of its fields', (_, locale) => {
    const providers = locale.providers as unknown as Record<string, { name: string; fields: Record<string, string> }>;
    for (const [key, fields] of Object.entries(KNOWN_PROVIDERS)) {
      expect(providers[key]?.name, key).toBeTruthy();
      for (const field of fields) expect(providers[key]?.fields[field], `${key}.${field}`).toBeTruthy();
    }
  });
});
