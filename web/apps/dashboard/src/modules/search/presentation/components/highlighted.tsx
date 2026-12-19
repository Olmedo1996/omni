import { highlight, type Snippet } from '../../domain/search';

/** A snippet with its matching words marked. Plain text only: never HTML from the message. */
export function Highlighted({ snippet }: { snippet: Snippet }) {
  const parts = highlight(snippet);
  return (
    <span>
      {snippet.cutStart && '… '}
      {parts.map((p, i) =>
        p.mark ? (
          // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one snippet never move
          <mark key={i} className="rounded-sm bg-yellow-200 px-0.5 text-foreground dark:bg-yellow-500/40">
            {p.text}
          </mark>
        ) : (
          // biome-ignore lint/suspicious/noArrayIndexKey: the parts of one snippet never move
          <span key={i}>{p.text}</span>
        ),
      )}
      {snippet.cutEnd && ' …'}
    </span>
  );
}
