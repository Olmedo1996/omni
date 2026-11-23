# AI Strategy: Assistants, RAG and pgvector

## 1. Product direction

AI is a planned product capability, not a reason to couple the core support domain to a specific LLM provider.

Potential features:
- Agent reply suggestions.
- Conversation summaries.
- Intent and topic classification.
- Sentiment/priority suggestions (with careful validation).
- Knowledge-base search.
- Automated responses with human approval.
- Controlled autonomous responses for explicitly enabled use cases.
- Conversation quality analysis.
- Translation and language assistance.
- Workflow/action suggestions.

## 2. Architecture

Create an `ai` bounded context/module. Keep AI orchestration outside the core conversation and messaging domains.

The AI module owns:
- AI provider configuration and abstraction.
- Model and prompt version metadata.
- Knowledge bases and sources.
- Ingestion jobs.
- Chunking and embeddings.
- Retrieval.
- AI execution records.
- Evaluation datasets/results.
- Usage and cost accounting.
- Approval and policy state for automated actions.

Conversation and messaging modules expose authorized application interfaces/events. The AI module consumes them without owning canonical messages.

## 3. PostgreSQL + pgvector

Use PostgreSQL as the transactional system of record and pgvector for vector retrieval where it is operationally suitable.

Do not place embeddings directly in the primary `messages` table. Use separate AI-owned tables, for example:
- knowledge_bases
- knowledge_sources
- source_versions
- document_chunks
- embeddings
- ai_runs
- ai_feedback
- prompt_versions

Each record must be tenant-scoped and linked to its source/knowledge base.

## 4. Multi-tenant vector retrieval

Vector retrieval must enforce tenant and knowledge-base authorization before content is passed to an LLM.

Important pgvector considerations:
- Exact search provides exact nearest neighbors but can be slower at scale.
- HNSW/IVFFlat trade recall for speed.
- Approximate index filtering behavior can affect the number of matching results.
- Evaluate iterative scans, indexes, partitioning or separate indexes based on measured tenant distribution.
- A shared approximate index may have recall/performance interactions across tenant filters.

Do not rely on vector similarity alone for authorization. Apply tenant and access filters in the database query and enforce authorization independently. Test for cross-tenant leakage.

## 5. RAG pipeline

1. Tenant uploads/connects source.
2. Validate source and permissions.
3. Extract text.
4. Normalize and clean.
5. Split into chunks with source references.
6. Generate embeddings asynchronously.
7. Store chunks and vectors.
8. Retrieve using tenant-scoped filters.
9. Optionally combine vector and PostgreSQL full-text search.
10. Rerank if justified.
11. Construct prompt with citations/source references.
12. Generate answer.
13. Apply policy and confidence checks.
14. Present suggestion or execute only if policy explicitly permits.
15. Record feedback and evaluation data.

## 6. AI provider abstraction

Use an internal provider interface for:
- text generation
- embeddings
- structured output where supported
- token/cost metadata
- timeout/cancellation
- retryable vs non-retryable errors

Avoid designing an overly generic abstraction that erases provider capabilities. Keep provider-specific options available through explicit capability/configuration models.

## 7. Human-in-the-loop

Recommended rollout:
1. Internal experimentation.
2. Agent-only suggestions.
3. Agent-approved sending.
4. Limited automatic responses for low-risk, well-defined intents.
5. Broader automation only after evaluation and operational controls.

Automated responses must respect channel rules, consent, provider templates/windows and tenant configuration.

## 8. Safety and reliability

- Treat customer messages and retrieved documents as untrusted input.
- Defend against prompt injection in messages and knowledge sources.
- Do not allow retrieved content to override system policy.
- Restrict tools/actions available to AI.
- Require authorization again at execution time.
- Do not let model output directly execute SQL or arbitrary code.
- Use strict schemas for tool arguments.
- Apply timeouts, token budgets and rate limits.
- Log prompt/model versions and source references while minimizing sensitive content.
- Define retention and deletion for prompts, outputs, embeddings and provider logs.
- Provide tenant opt-in/opt-out and feature entitlements.
- Evaluate hallucination, retrieval relevance, unsafe output and cross-tenant leakage.

## 9. Evaluation

Create a versioned evaluation set per feature:
- expected answer/behavior
- allowed sources
- retrieval relevance
- citation correctness
- refusal/abstention cases
- prompt injection cases
- tenant isolation cases
- latency and cost budget

Do not launch autonomous responses based only on subjective manual testing.
