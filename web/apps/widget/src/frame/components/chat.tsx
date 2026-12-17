import { useEffect, useRef, useState } from 'preact/hooks';

import type { Message } from '../controller';
import { useController, useT } from '../use-controller';

function time(locale: string, iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? ''
    : new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' }).format(d);
}

function Bubble({ m }: { m: Message }) {
  const [c, s] = useController();
  const t = useT();
  const mine = m.from === 'visitor';
  const who = mine ? t('chat.you') : m.senderName || t('chat.agent');
  return (
    <li class={mine ? 'msg mine' : 'msg'}>
      {!mine && <span class="msg-name">{who}</span>}
      <div class="bubble">
        <span class="sr-only">{`${who}: `}</span>
        {m.body}
      </div>
      <div class="msg-meta">
        {m.local === 'sending' && <span>{t('chat.sending')}</span>}
        {m.local === 'failed' && (
          <>
            <span class="err">{t('chat.failed')}</span>
            <button type="button" class="link" onClick={() => void c.retry(m.id)}>
              {t('chat.retry')}
            </button>
          </>
        )}
        {!m.local && <time dateTime={m.createdAt}>{time(s.locale, m.createdAt)}</time>}
      </div>
    </li>
  );
}

function EmailCard() {
  const [c, s] = useController();
  const t = useT();
  const [email, setEmail] = useState('');
  if (s.emailSaved) return <p class="note">{t('email.saved', { email: s.emailSaved })}</p>;
  if (!s.askEmail) return null;
  const err = s.fieldErrors.email;
  return (
    <form
      class="card email"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        void c.saveEmail(email);
      }}
    >
      <p>{t('email.title')}</p>
      <label class="sr-only" for="email-card">
        {t('email.label')}
      </label>
      <div class="row">
        <input
          id="email-card"
          type="email"
          autocomplete="email"
          placeholder={t('email.label')}
          maxLength={320}
          aria-invalid={!!err}
          value={email}
          onInput={(e) => setEmail((e.target as HTMLInputElement).value)}
        />
        <button type="submit" class="btn primary">
          {t('email.save')}
        </button>
      </div>
      {err && <p class="field-err">{t(err)}</p>}
      <button type="button" class="link" onClick={() => c.skipEmail()}>
        {t('email.skip')}
      </button>
    </form>
  );
}

function Composer() {
  const [c, s] = useController();
  const t = useT();
  const [text, setText] = useState('');
  const ref = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    if (s.open) ref.current?.focus();
  }, [s.open]);
  const submit = () => {
    if (text.trim() === '') return;
    void c.send(text);
    setText('');
  };
  return (
    <form
      class="composer"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <label class="sr-only" for="composer">
        {t('chat.placeholder')}
      </label>
      <textarea
        id="composer"
        ref={ref}
        rows={1}
        maxLength={4000}
        placeholder={t('chat.placeholder')}
        disabled={!!s.blocked}
        value={text}
        onInput={(e) => {
          setText((e.target as HTMLTextAreaElement).value);
          c.typing();
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
            e.preventDefault();
            submit();
          }
        }}
      />
      <button type="submit" class="send" aria-label={t('chat.send')} disabled={!!s.blocked || text.trim() === ''}>
        <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" fill="currentColor">
          <path d="M3 20.5l18-8.5L3 3.5v6.6l12 1.9-12 1.9z" />
        </svg>
      </button>
    </form>
  );
}

export function Chat() {
  const [c, s] = useController();
  const t = useT();
  const end = useRef<HTMLDivElement>(null);
  const count = s.messages.length;
  // biome-ignore lint/correctness/useExhaustiveDependencies: scroll when messages or typing change
  useEffect(() => {
    end.current?.scrollIntoView?.({ block: 'end' });
  }, [count, s.agentTyping, s.askEmail]);
  return (
    <>
      <div class="log-wrap">
        {s.more && (
          <button type="button" class="link center" onClick={() => void c.loadOlder()}>
            {t('chat.older')}
          </button>
        )}
        {count === 0 && <p class="empty">{s.config?.welcome_tagline || t('chat.empty')}</p>}
        <div role="log" aria-live="polite" aria-label={t('chat.log')}>
          <ol class="log">
            {s.messages.map((m) => (
              <Bubble key={m.id} m={m} />
            ))}
          </ol>
        </div>
        {s.agentTyping !== null && (
          <p class="typing" aria-live="polite">
            {t('chat.typing', { name: s.agentTyping || t('chat.agent') })}
          </p>
        )}
        <EmailCard />
        {s.conversation?.resolved && <p class="note">{t('chat.resolved')}</p>}
        <div ref={end} />
      </div>
      <Composer />
    </>
  );
}
