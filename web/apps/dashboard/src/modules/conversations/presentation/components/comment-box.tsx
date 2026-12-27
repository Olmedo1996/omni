import { Button } from '@omni/ui/components/button';
import { Textarea } from '@omni/ui/components/textarea';
import { EyeIcon, EyeOffIcon, GlobeIcon, LockIcon, MessageSquareIcon } from 'lucide-react';
import { useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { MAX_PRIVATE_REPLY, MAX_PUBLIC_REPLY, privateReplyState, replyProblem } from '../../domain/comments';
import type { CommentReply, Message } from '../../domain/conversation';

/** Answering and hiding comments of posts in the thread (spec 0061): the page sends them. */
export interface ThreadComments {
  /**
   * Rejects when it did not go; the box then keeps the text. clientId stays the same for the
   * tries of one box, so a retry after a lost answer does not send twice.
   */
  onReply: (m: Message, kind: CommentReply, body: string, clientId: string) => Promise<void>;
  onHide: (m: Message, hidden: boolean) => void;
}

/** On top of a comment: where it was written, a link to the post and whether it is hidden. */
export function CommentHeader({ m }: { m: Message }) {
  const { t } = useTranslation();
  const c = m.comment;
  if (!c) return null;
  return (
    <span className="mb-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs font-medium opacity-80">
      <span className="flex items-center gap-1">
        <MessageSquareIcon className="size-3" aria-hidden="true" />
        {c.parentRef ? t('comments.inThread') : t('comments.commented')}
      </span>
      {c.postUrl ? (
        <a href={c.postUrl} target="_blank" rel="noreferrer noopener" className="underline underline-offset-2">
          {t('comments.viewPost')}
        </a>
      ) : null}
      {c.hidden ? (
        <span className="flex items-center gap-1">
          <EyeOffIcon className="size-3" aria-hidden="true" />
          {t('comments.hidden')}
        </span>
      ) : null}
    </span>
  );
}

/** On omni's answer to a comment: how it went out. */
export function CommentReplyMark({ kind }: { kind: CommentReply }) {
  const { t } = useTranslation();
  const Icon = kind === 'public' ? GlobeIcon : LockIcon;
  return (
    <span className="mb-1 flex items-center gap-1 text-xs font-medium opacity-80">
      <Icon className="size-3" aria-hidden="true" />
      {kind === 'public' ? t('comments.sentPublic') : t('comments.sentPrivate')}
    </span>
  );
}

/** Under a comment: the two answers and hiding, each answer in its own box (never the composer). */
export function CommentActions({
  m,
  now,
  formatDate,
  comments,
}: {
  m: Message;
  now: Date;
  formatDate: (d: Date) => string;
  comments: ThreadComments;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState<CommentReply | null>(null);
  const c = m.comment;
  if (!c) return null;
  const privateState = privateReplyState(m, now);
  return (
    <div className="flex w-full max-w-[85%] flex-col gap-1">
      <div className="flex flex-wrap items-center gap-1">
        <Button
          type="button"
          variant="outline"
          size="sm"
          aria-pressed={open === 'public'}
          onClick={() => setOpen(open === 'public' ? null : 'public')}
        >
          <GlobeIcon aria-hidden="true" />
          {t('comments.publicReply')}
        </Button>
        {privateState === 'available' ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            aria-pressed={open === 'private'}
            onClick={() => setOpen(open === 'private' ? null : 'private')}
          >
            <LockIcon aria-hidden="true" />
            {t('comments.privateReply')}
          </Button>
        ) : null}
        <Button type="button" variant="ghost" size="sm" onClick={() => comments.onHide(m, !c.hidden)}>
          {c.hidden ? <EyeIcon aria-hidden="true" /> : <EyeOffIcon aria-hidden="true" />}
          {c.hidden ? t('comments.show') : t('comments.hide')}
        </Button>
      </div>
      <span className="px-1 text-[11px] text-muted-foreground">
        {privateState === 'available'
          ? t('comments.privateLeft', { when: formatDate(c.privateReplyUntil) })
          : privateState === 'used'
            ? t('comments.privateUsed')
            : t('comments.privateExpired')}
      </span>
      {open ? (
        <ReplyBox
          key={open}
          kind={open}
          onCancel={() => setOpen(null)}
          onSend={async (body, clientId) => {
            await comments.onReply(m, open, body, clientId);
            setOpen(null);
          }}
        />
      ) : null}
    </div>
  );
}

function ReplyBox({
  kind,
  onSend,
  onCancel,
}: {
  kind: CommentReply;
  onSend: (body: string, clientId: string) => Promise<void>;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  const clientId = useRef(crypto.randomUUID());
  const [body, setBody] = useState('');
  const [sending, setSending] = useState(false);
  const problem = replyProblem(body, kind);
  const max = kind === 'public' ? MAX_PUBLIC_REPLY : MAX_PRIVATE_REPLY;
  const send = async () => {
    if (problem || sending) return;
    setSending(true);
    try {
      await onSend(body, clientId.current);
    } catch {
      // The page says why; the text stays for another try.
    } finally {
      setSending(false);
    }
  };
  return (
    <form
      className="flex flex-col gap-1 rounded-lg border bg-background p-2"
      onSubmit={(e) => {
        e.preventDefault();
        void send();
      }}
    >
      <Textarea
        aria-label={kind === 'public' ? t('comments.publicLabel') : t('comments.privateLabel')}
        placeholder={kind === 'public' ? t('comments.publicPlaceholder') : t('comments.privatePlaceholder')}
        value={body}
        autoFocus
        rows={3}
        onChange={(e) => setBody(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Escape') onCancel();
          if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
            e.preventDefault();
            void send();
          }
        }}
      />
      {problem === 'too_long' ? (
        <span role="alert" className="text-xs text-destructive">
          {t('comments.tooLong', { max })}
        </span>
      ) : null}
      <div className="flex justify-end gap-1">
        <Button type="button" variant="ghost" size="sm" onClick={onCancel}>
          {t('comments.cancel')}
        </Button>
        <Button type="submit" size="sm" disabled={problem !== null || sending}>
          {t('comments.send')}
        </Button>
      </div>
    </form>
  );
}
