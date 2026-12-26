import { VersionsList } from '../components/message-changes';
import { useMessageVersions } from '../hooks/queries';

/** The earlier texts of one message (spec 0055), read when the person opens them. */
export function MessageVersions({ conversationId, messageId }: { conversationId: string; messageId: string }) {
  const q = useMessageVersions(conversationId, messageId, true);
  return <VersionsList versions={q.data} loading={q.isPending} failed={q.isError} />;
}
