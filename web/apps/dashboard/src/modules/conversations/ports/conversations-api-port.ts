import type { BulkRequest, BulkResult } from '../domain/bulk';
import type { ChannelCount } from '../domain/channel-count';
import type {
  CommentReply,
  Conversation,
  ConversationCounts,
  ConversationFilter,
  ConversationPage,
  EmailBody,
  FileSettings,
  Message,
  MessageEdit,
  MessagePage,
  MessageRedaction,
  MessageVersion,
  OutgoingMessage,
  Priority,
  ResolveValue,
  TagUse,
  TeamScope,
  TemplatePage,
  UploadedFile,
} from '../domain/conversation';
import type { Reaction } from '../domain/reactions';
import type { ScheduleChange, ScheduledMessage, ScheduleToSend } from '../domain/scheduled';
import type { Activity } from '../domain/timeline';

/**
 * What the inbox needs from the backend, one method per endpoint (spec 0015 §7). Failures reject
 * with the errors of domain/errors.ts; a 401 rejects with UnauthenticatedError. There are no use
 * case wrappers: each call is one request with no rule of its own.
 */
export interface ConversationsApiPort {
  /** `advanced`: the filter of spec 0038 as JSON, sent as `filter`. */
  list(
    filter: ConversationFilter,
    team: TeamScope | null,
    cursor: string | null,
    advanced?: string,
  ): Promise<ConversationPage>;
  counts(): Promise<ConversationCounts>;
  get(id: string): Promise<Conversation>;
  /** The newest messages first page; `beforeSeq` asks for older ones. */
  messages(id: string, beforeSeq: number | null): Promise<MessagePage>;
  /** The rules that acted on the conversation, oldest first (spec 0031). */
  /** The newest conversations of a contact, any status (spec 0039 §7). */
  byContact(contactId: string, channel?: string): Promise<Conversation[]>;
  /** How many conversations of a contact each channel holds, most first (spec 0065). */
  contactChannels(contactId: string): Promise<ChannelCount[]>;
  /** What happened to the conversation (spec 0011), for the thread (spec 0039). */
  activity(id: string): Promise<Activity[]>;
  /** The sanitized HTML of a mail of the conversation (spec 0035). */
  messageEmail(id: string, messageId: string): Promise<EmailBody>;
  send(id: string, message: OutgoingMessage): Promise<Message>;
  claim(id: string): Promise<Conversation>;
  /** «Detener»: ends the AI assistant's attention; the conversation waits in the queue (spec 0048). */
  stopAssistant(id: string): Promise<Conversation>;
  /** «Detener»: ends the flow that attends it; the conversation waits in the queue (spec 0063). */
  stopFlow(id: string): Promise<Conversation>;
  /** `userId` null returns the conversation to the queue. */
  assign(id: string, userId: string | null, version: number): Promise<Conversation>;
  /** attributes: values stored in the same step, for the attributes required to resolve (spec 0053). */
  resolve(id: string, version: number, attributes?: Record<string, ResolveValue>): Promise<Conversation>;
  reopen(id: string, version: number): Promise<Conversation>;
  /** Spec 0052: until a time, or with null until the customer writes. */
  snooze(id: string, until: Date | null): Promise<Conversation>;
  markRead(id: string, seq: number): Promise<void>;
  /** Tells the web chat visitor that the person is writing, or stopped (spec 0028). */
  setTyping(id: string, typing: boolean): Promise<void>;
  /** Puts, changes or removes (emoji "") the person's reaction to a message (spec 0045); the message's reactions. */
  setReaction(id: string, messageId: string, emoji: string): Promise<Reaction[]>;
  /** Spec 0055. A new text for a message or note; the message as it is now. */
  editMessage(id: string, messageId: string, edit: MessageEdit): Promise<Message>;
  /** Spec 0061. Answers a comment in public or by its one private message; the same client id returns the first answer. */
  replyComment(
    id: string,
    messageId: string,
    kind: CommentReply,
    body: string,
    clientMessageId: string,
  ): Promise<Message>;
  /** Spec 0061. Hides the comment on its post, or shows it again. */
  setCommentHidden(id: string, messageId: string, hidden: boolean): Promise<Message>;
  /** Spec 0066. Hides data in a stored message by hand; the message as it is now. */
  redactMessage(id: string, messageId: string, r: MessageRedaction): Promise<Message>;
  /** Spec 0055. Takes a message or note back; deleting it again changes nothing. */
  deleteMessage(id: string, messageId: string): Promise<void>;
  /** Spec 0055. The earlier texts of a message, oldest first. */
  messageVersions(id: string, messageId: string): Promise<MessageVersion[]>;
  setPriority(id: string, priority: Priority, version: number): Promise<Conversation>;
  /** The tags become exactly this set; no version involved. */
  setTags(id: string, tags: string[]): Promise<Conversation>;
  tagSuggestions(): Promise<TagUse[]>;
  /** Hands it to a team, or takes the team away with null (spec 0019). */
  setTeam(id: string, teamId: string | null, version: number): Promise<Conversation>;
  /** The approved templates of the inbox's channel (spec 0020), one page at a time. */
  templates(inboxId: string, cursor: string | null): Promise<TemplatePage>;
  /** One action on up to 100 conversations, each with its own outcome (spec 0026). */
  bulk(request: BulkRequest): Promise<BulkResult>;
  /** What the storage allows: whether uploads work, the size limit, the map tiles (spec 0029). */
  fileSettings(): Promise<FileSettings>;
  /** Uploads one file for this conversation; it is sent later with the message. */
  upload(conversationId: string, file: File): Promise<UploadedFile>;
  /** Spec 0083. The messages waiting to go, and those that did not go in the last week. */
  scheduled(id: string): Promise<ScheduledMessage[]>;
  /** Spec 0083. Schedules a reply; a retry with the same client id returns the first one. */
  schedule(id: string, m: ScheduleToSend): Promise<ScheduledMessage>;
  /** Spec 0083. Changes one that waits. */
  updateScheduled(id: string, scheduledId: string, c: ScheduleChange): Promise<ScheduledMessage>;
  /** Spec 0083. Cancels one that waits, or takes one that did not go off the list. */
  cancelScheduled(id: string, scheduledId: string): Promise<void>;
}
