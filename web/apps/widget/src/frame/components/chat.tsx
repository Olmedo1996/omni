import { useEffect, useRef, useState } from 'preact/hooks';

import type { Message } from '../controller';
import { useController, useT } from '../use-controller';
import { accept, Drafts, Files } from './files';

function time(locale: string, iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime())
    ? ''
    : new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' }).format(d);
}

// The quick reactions the visitor can pick (spec 0045); the same as the panel's.
const QUICK = ['👍', '❤️', '🔥', '🎉', '😢', '🙏'];

function Reactions({ m }: { m: Message }) {
  const [c] = useController();
  const t = useT();
  const [open, setOpen] = useState(false);
  const canReact = m.from === 'agent' && !m.local;
  if (!canReact && m.reactions.length === 0) return null;
  const mine = m.reactions.find((r) => r.from === 'visitor')?.emoji ?? '';
  return (
    <div class="reactions">
      {m.reactions.map((r) =>
        r.from === 'visitor' ? (
          <button
            key={`v${r.emoji}`}
            type="button"
            class="chip mine"
            aria-pressed="true"
            aria-label={t('reactions.yours', { emoji: r.emoji })}
            onClick={() => void c.react(m.id, r.emoji)}
          >
            {r.emoji}
          </button>
        ) : (
          <span key={`a${r.emoji}`} class="chip" role="img" aria-label={t('reactions.agent', { emoji: r.emoji })}>
            {r.emoji}
          </span>
        ),
      )}
      {canReact && (
        <button
          type="button"
          class="chip add"
          aria-expanded={open}
          aria-label={t('reactions.add')}
          onClick={() => setOpen(!open)}
        >
          +
        </button>
      )}
      {canReact && open && (
        <div class="picker" role="toolbar" aria-label={t('reactions.add')}>
          {QUICK.map((e) => (
            <button
              key={e}
              type="button"
              aria-pressed={e === mine}
              aria-label={t('reactions.with', { emoji: e })}
              onClick={() => {
                setOpen(false);
                void c.react(m.id, e);
              }}
            >
              {e}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

/** The choices of an agent's message (spec 0062): a tap answers with one; the last one chosen is marked. */
function Options({ m }: { m: Message }) {
  const [c, s] = useController();
  const t = useT();
  return (
    <fieldset class="options">
      <legend class="sr-only">{t('options.label')}</legend>
      {m.options?.map((o) => {
        const chosen = o.key === m.chosenKey;
        return (
          <button
            key={o.key}
            type="button"
            class={chosen ? 'option chosen' : 'option'}
            aria-pressed={chosen}
            disabled={!!s.blocked}
            onClick={() => void c.choose(m.id, o.key)}
          >
            <span>{o.title}</span>
            {o.description && <span class="option-desc">{o.description}</span>}
          </button>
        );
      })}
    </fieldset>
  );
}

const FACES = ['😞', '😕', '😐', '🙂', '😄'];

/**
 * The satisfaction survey inside the chat (spec 0079): five faces and a comment. The visitor
 * can change the answer while the survey is open; once it closes, the card says so.
 */
function Survey({ m }: { m: Message }) {
  const [c] = useController();
  const t = useT();
  const sv = m.survey;
  const [rating, setRating] = useState<number | null>(sv?.rating ?? null);
  const [comment, setComment] = useState(sv?.comment ?? '');
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  if (!sv) return null;
  const locked = !sv.open || busy;
  const changed = rating !== sv.rating || comment.trim() !== sv.comment;
  return (
    <form
      class="survey"
      onSubmit={(e) => {
        e.preventDefault();
        if (rating === null || !changed) return;
        setBusy(true);
        void c.answerSurvey(m.id, rating, comment.trim()).then((ok) => {
          setBusy(false);
          setSaved(ok);
        });
      }}
    >
      <fieldset class="survey-faces" disabled={locked}>
        <legend class="sr-only">{t('survey.label')}</legend>
        {FACES.map((face, i) => (
          <button
            key={face}
            type="button"
            class={rating === i + 1 ? 'face chosen' : 'face'}
            aria-pressed={rating === i + 1}
            aria-label={t('survey.rate', { n: String(i + 1) })}
            onClick={() => {
              setRating(i + 1);
              setSaved(false);
            }}
          >
            {face}
          </button>
        ))}
      </fieldset>
      {sv.open ? (
        <>
          <label class="sr-only" for={`survey-${sv.id}`}>
            {t('survey.comment')}
          </label>
          <textarea
            id={`survey-${sv.id}`}
            rows={2}
            maxLength={1000}
            placeholder={t('survey.comment')}
            value={comment}
            disabled={locked}
            onInput={(e) => {
              setComment((e.target as HTMLTextAreaElement).value);
              setSaved(false);
            }}
          />
          <button type="submit" class="survey-send" disabled={locked || rating === null || !changed}>
            {sv.rating === null ? t('survey.send') : t('survey.change')}
          </button>
          {saved && <p class="survey-note">{t('survey.thanks')}</p>}
        </>
      ) : (
        <p class="survey-note">{sv.rating === null ? t('survey.closed') : t('survey.closedAnswered')}</p>
      )}
    </form>
  );
}

function Bubble({ m }: { m: Message }) {
  const [c, s] = useController();
  const t = useT();
  const mine = m.from === 'visitor';
  const who = mine ? t('chat.you') : m.senderName || t('chat.agent');
  return (
    <li class={mine ? 'msg mine' : 'msg'}>
      {!mine && <span class="msg-name">{who}</span>}
      {m.quote && (
        <div class="quote">
          {m.quote.available ? (
            <>
              <span class="quote-who">{m.quote.from === 'visitor' ? t('chat.you') : t('chat.agent')}</span>
              <span>{m.quote.excerpt || t('chat.quoteFile')}</span>
            </>
          ) : (
            <span>{t('chat.quoteUnavailable')}</span>
          )}
        </div>
      )}
      {m.deleted ? (
        <div class="bubble deleted">
          <span class="sr-only">{`${who}: `}</span>
          {t('chat.deleted')}
        </div>
      ) : (
        <>
          <Files files={m.files} />
          {(m.body || m.files.length === 0) && (
            <div class="bubble">
              <span class="sr-only">{`${who}: `}</span>
              {m.body}
            </div>
          )}
          {m.options && <Options m={m} />}
          {m.survey && <Survey key={m.survey.id} m={m} />}
          <Reactions m={m} />
        </>
      )}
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
        {m.edited && !m.deleted && <span>{t('chat.edited')}</span>}
        {!m.local && !m.deleted && !s.blocked && (
          <button type="button" class="link" onClick={() => c.quote(m.id)}>
            {t('chat.reply')}
          </button>
        )}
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
  const picker = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (s.open) ref.current?.focus();
  }, [s.open]);
  const files = s.config?.allow_attachments && (s.config.accepted_kinds?.length ?? 0) > 0;
  const ready = s.drafts.length > 0 && s.drafts.every((d) => d.state === 'ready');
  const canSend = !s.blocked && (text.trim() !== '' || ready) && s.drafts.every((d) => d.state === 'ready');
  const submit = () => {
    if (!canSend) return;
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
      onDragOver={(e) => files && e.preventDefault()}
      onDrop={(e) => {
        if (!files) return;
        e.preventDefault();
        c.attach([...(e.dataTransfer?.files ?? [])]);
      }}
    >
      {s.replyTo && (
        <div class="replying">
          <span>
            {t('chat.replyingTo', {
              name: s.replyTo.from === 'visitor' ? t('chat.you') : s.replyTo.senderName || t('chat.agent'),
            })}
          </span>
          <button type="button" class="link" aria-label={t('chat.cancelReply')} onClick={() => c.quote(null)}>
            ×
          </button>
        </div>
      )}
      <Drafts />
      {files && (
        <>
          <input
            ref={picker}
            type="file"
            multiple
            hidden
            tabIndex={-1}
            accept={accept(s.config?.accepted_kinds)}
            onChange={(e) => {
              const input = e.target as HTMLInputElement;
              c.attach([...(input.files ?? [])]);
              input.value = '';
            }}
          />
          <button
            type="button"
            class="attach"
            aria-label={t('files.attach')}
            disabled={!!s.blocked}
            onClick={() => picker.current?.click()}
          >
            <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" fill="currentColor">
              <path d="M16.5 6.5v10a4.5 4.5 0 0 1-9 0V5a3 3 0 0 1 6 0v10.5a1.5 1.5 0 0 1-3 0V6.5H9v9a3 3 0 0 0 6 0V5a4.5 4.5 0 0 0-9 0v11.5a6 6 0 0 0 12 0v-10z" />
            </svg>
          </button>
        </>
      )}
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
        onPaste={(e) => {
          const pasted = [...(e.clipboardData?.files ?? [])];
          if (files && pasted.length > 0 && !e.clipboardData?.getData('text/plain')) {
            e.preventDefault();
            c.attach(pasted);
          }
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
            e.preventDefault();
            submit();
          }
        }}
      />
      <button type="submit" class="send" aria-label={t('chat.send')} disabled={!canSend}>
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
