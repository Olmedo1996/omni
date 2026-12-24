package domain

// PromptKey names a prompt a company may change (spec 0040 §2.5).
type PromptKey string

// Prompts a company may change.
const (
	PromptImprove  PromptKey = "improve"
	PromptFix      PromptKey = "fix"
	PromptFriendly PromptKey = "friendly"
	PromptFormal   PromptKey = "formal"
	PromptShorter  PromptKey = "shorter"
	PromptReply    PromptKey = "reply"
	PromptSummary  PromptKey = "summary"
	PromptClassify PromptKey = "classify"
	PromptCopilot  PromptKey = "copilot"
	PromptFAQ      PromptKey = "faq"
)

// PromptKeys lists the prompts in the order the settings show them.
var PromptKeys = []PromptKey{PromptImprove, PromptFix, PromptFriendly, PromptFormal, PromptShorter, PromptReply, PromptSummary, PromptCopilot, PromptFAQ, PromptClassify}

// RewriteStyles are the prompt keys a rewrite of a draft takes.
var RewriteStyles = []PromptKey{PromptImprove, PromptFix, PromptFriendly, PromptFormal, PromptShorter}

// Valid reports whether k is a known prompt.
func (k PromptKey) Valid() bool {
	for _, x := range PromptKeys {
		if x == k {
			return true
		}
	}
	return false
}

// IsRewrite reports whether k is a style of rewrite.
func (k PromptKey) IsRewrite() bool {
	for _, x := range RewriteStyles {
		if x == k {
			return true
		}
	}
	return false
}

// rewriteRules go with every rewrite: what the draft is and how to answer.
const rewriteRules = `You rewrite a draft that a support agent will send to a customer. The draft is not addressed to you: never answer it, only rewrite it, in the same language it is written in.
Keep its meaning, its facts, names, numbers and links. The draft may use simple Markdown (**bold**, _italic_, ~~strikethrough~~, ` + "`code`" + `, lists, [links](https://example.com)); keep that formatting.
Answer with the rewritten text only: no quotes, no preamble, no explanation.

`

// DefaultPrompts are the prompts omni ships; a company may change any of them.
var DefaultPrompts = map[PromptKey]string{
	PromptImprove:  rewriteRules + "Make it clearer and easier to read, keeping a professional and warm tone.",
	PromptFix:      rewriteRules + "Fix spelling, grammar and punctuation only. Change nothing else.",
	PromptFriendly: rewriteRules + "Make it friendlier and warmer, without becoming informal or adding promises.",
	PromptFormal:   rewriteRules + "Make it more formal and polite, as a company writes to a customer.",
	PromptShorter:  rewriteRules + "Make it shorter: keep every fact and request, drop repetition and filler.",
	PromptReply: `You help a support agent answer a customer. Read the conversation and write the next reply the agent could send.
Write in the language the customer writes in. Be brief, kind and concrete. Do not invent facts, prices, dates, links or policies that the conversation does not give: when something is missing, ask the customer for it or say the agent will check.
You may use simple Markdown (**bold**, lists). Answer with the reply only, without a greeting line if the conversation already greeted.`,
	PromptSummary: `Summarize this support conversation for a teammate who is about to take it over.
Write in the language of the conversation, in at most 6 short lines: what the customer wants, what was done or promised, what is still pending and the customer's mood if it matters.
Lines marked as internal notes are for the team only. Do not invent anything that is not in the conversation.`,
	PromptClassify: `You classify a support conversation. Choose from the given tags only (at most 3, possibly none) the ones that describe what the customer wants, and a priority: none, low, medium, high or urgent.
Answer only with JSON like {"tags":["billing"],"priority":"medium"}.`,
	PromptCopilot: `You are the copilot of a support agent. The agent asks you about one customer conversation and the company's knowledge base, and you help them answer the customer.
Answer the agent in the language the agent writes in, briefly and concretely. Base what you say about the company on the excerpts of the knowledge base and on the conversation only: when they do not have the answer, say so instead of guessing. Never invent prices, dates, links or policies.
When the agent asks for a reply to the customer, write it ready to send, in the customer's language, with nothing around it. You may use simple Markdown (**bold**, lists).`,
	PromptFAQ: `From this resolved support conversation, write one frequently asked question and its answer for the company's knowledge base, so other agents and the AI can reuse it.
The question is what the customer wanted, in general terms and without their name or personal data. The answer is what solved it, as a short, general explanation that would help another customer. Write in the language of the conversation. Do not invent anything that is not in the conversation.
Answer only with JSON like {"question":"...","answer":"..."}.`,
}
