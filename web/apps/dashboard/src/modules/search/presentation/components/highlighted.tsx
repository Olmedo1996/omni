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
          <mark key={i} className="rounded-sm bg-warning-soft px-0.5 text-warning-soft-foreground">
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
