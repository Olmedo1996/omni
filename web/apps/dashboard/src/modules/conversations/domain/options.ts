/** Limits of a message with options (spec 0062 §5): what every channel can show. */
export const MAX_OPTIONS = 10;
export const MAX_OPTION_TITLE = 20;
export const MAX_OPTION_DESCRIPTION = 72;
export const MAX_LIST_BUTTON = 20;
export const MAX_OPTIONS_BODY = 1024;
/** How many options without descriptions WhatsApp shows as buttons. */
export const MAX_BUTTONS = 3;

/** One choice of a message with options; key is its position, "1" to "10". */
export interface MessageOption {
  key: string;
  title: string;
  description: string | null;
}

/** The choices of an outgoing message and the one the contact chose last. */
export interface MessageOptions {
  items: MessageOption[];
  listButton: string | null;
  chosenKey: string | null;
  chosenAt: Date | null;
}

/** What a message of the contact chose: the key and the title as it was sent. */
export interface ChosenOption {
  key: string;
  title: string;
}

/** A choice as the person writes it, before it has a key. */
export interface OptionDraft {
  title: string;
  description: string;
}

/** Options as they go with a message, a saved reply or a rule. */
export interface OptionsToSend {
  items: OptionDraft[];
  listButton?: string;
}

/** How the contact will see the options. */
export type OptionsLook = 'buttons' | 'list' | 'text';

/**
 * How a channel shows them: WhatsApp-like channels with buttons take up to 3 without
 * descriptions as buttons and the rest as a list; a channel without buttons gets a numbered text.
 */
export function optionsLook(items: readonly OptionDraft[], buttons: boolean): OptionsLook {
  if (!buttons) return 'text';
  return items.length > MAX_BUTTONS || items.some((i) => i.description.trim() !== '') ? 'list' : 'buttons';
}

/** A title as compared: lowercase, without accents, single spaces. */
export function foldTitle(s: string): string {
  return s
    .normalize('NFD')
    .replace(/\p{Mn}/gu, '')
    .toLowerCase()
    .split(/\s+/)
    .filter(Boolean)
    .join(' ');
}

export type OptionProblem = 'empty' | 'too_long' | 'duplicate';

/** What is wrong with each choice, by position, and with the whole: null when they can go. */
export function optionsProblems(items: readonly OptionDraft[]): {
  count: boolean;
  items: Array<{ title: OptionProblem | null; description: 'too_long' | null }>;
} {
  const seen = new Set<string>();
  const out = items.map((it) => {
    const t = it.title.trim();
    let title: OptionProblem | null = null;
    if (t === '') title = 'empty';
    else if ([...t].length > MAX_OPTION_TITLE) title = 'too_long';
    else if (seen.has(foldTitle(t))) title = 'duplicate';
    seen.add(foldTitle(t));
    return {
      title,
      description: [...it.description.trim()].length > MAX_OPTION_DESCRIPTION ? ('too_long' as const) : null,
    };
  });
  return { count: items.length === 0 || items.length > MAX_OPTIONS, items: out };
}

/** Whether the options and their text can go. */
export function optionsReady(body: string, items: readonly OptionDraft[], listButton = ''): boolean {
  const p = optionsProblems(items);
  const text = body.trim();
  return (
    !p.count &&
    p.items.every((i) => !i.title && !i.description) &&
    text !== '' &&
    [...text].length <= MAX_OPTIONS_BODY &&
    [...listButton.trim()].length <= MAX_LIST_BUTTON
  );
}

/** The options trimmed, as the API takes them. */
export function cleanOptions(items: readonly OptionDraft[], listButton: string): OptionsToSend {
  const button = listButton.trim();
  return {
    items: items.map((i) => ({ title: i.title.trim(), description: i.description.trim() })),
    ...(button ? { listButton: button } : {}),
  };
}
