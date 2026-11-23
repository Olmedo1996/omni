# AI Agent Workflow

## 1. Operating model

Use docs-first, spec-driven development. Agents are contributors, not autonomous architects with unrestricted authority.

Architecture and product decisions are approved and recorded. Implementation tasks must reference an approved specification.

## 2. Agent roles

### Product Research Agent
- Studies Chatwoot workflows, documentation and permitted source references.
- Produces feature inventory, behavior notes, edge cases and evidence links.
- Does not decide implementation architecture.

### Architecture Agent
- Maintains architecture, bounded contexts, dependency rules and ADRs.
- Reviews cross-module design.
- Does not silently override accepted decisions.

### Backend Agent
- Implements Go modules and application use cases.
- Owns backend tests and migrations within assigned module.
- Does not change unrelated module internals.

### Channel Integration Agent
- Implements provider adapters and provider capability documentation.
- Verifies current official API requirements.
- Owns webhook fixtures and adapter contract tests.

### Frontend Agent
- Implements React/Vite features using approved API contracts.
- Uses TanStack Query for server state and Zustand only for UI state.
- Does not recreate backend business rules.

### QA/Security Agent
- Reviews acceptance criteria, test coverage, concurrency and tenant isolation.
- Performs adversarial access tests and failure scenarios.
- Can block acceptance when critical invariants fail.

### DevOps/Observability Agent
- Maintains local environment, CI, deployment templates and telemetry.
- Ensures secrets and sensitive data are not exposed.

One agent may perform multiple roles. Avoid concurrent edits to the same files, migrations or shared contracts without coordination.

## 3. Standard workflow

1. Product discovery.
2. Domain analysis.
3. Architecture review.
4. ADR if a structural decision is needed.
5. Feature specification.
6. Implementation plan.
7. Small task breakdown.
8. Implementation.
9. Unit and integration tests.
10. Security/concurrency review.
11. Acceptance review.
12. Documentation update.

## 4. Feature specification template

Every feature specification should include:
- Problem statement.
- Goals and non-goals.
- Actors.
- Tenant/resource scope.
- Domain concepts.
- User flows.
- Business rules/invariants.
- API contracts.
- Events.
- Persistence changes.
- Permissions.
- Failure cases.
- Concurrency/idempotency.
- Observability/audit.
- Tests.
- Acceptance criteria.
- Rollout/feature flag requirements.

## 5. Task sizing

Tasks should be small enough to review. Each task must state:
- Owned module.
- Files/packages likely affected.
- Dependencies.
- Acceptance criteria.
- Tests to run.
- Whether migrations/contracts/ADR change.

Do not ask one agent to build the entire platform in one task.

## 6. Parallelism rules

Safe parallel work:
- Independent documentation research.
- Frontend screens against approved mock contracts.
- Independent provider adapters after contracts are stable.
- Tests for frozen interfaces.
- Infrastructure work not changing application schema.

Coordinate before parallel work on:
- Shared domain types.
- OpenAPI contracts.
- Database migrations.
- Event schemas.
- Authentication/tenant middleware.
- Shared UI primitives.

## 7. Definition of Ready

A task is ready when:
- Requirement is clear.
- Bounded context and owner are known.
- Dependencies/contracts are available.
- Acceptance criteria are testable.
- Security/tenant implications are identified.

## 8. Definition of Done

A task is done when:
- Behavior meets acceptance criteria.
- Tests are added and pass.
- Relevant lint/typecheck/build passes.
- Tenant authorization is enforced.
- Errors are handled and observable.
- API/events/docs are updated.
- No secrets or sensitive payloads are logged.
- No unrelated changes are included.
- Agent reports tests, limitations and risks.

## 9. Suggested Spec Kit flow

Use the installed/current Spec Kit commands and templates after checking their current syntax. Conceptually:
- Constitution: permanent project principles.
- Specify: product behavior and acceptance criteria.
- Plan: architecture/technology implementation plan.
- Tasks: dependency-aware implementation tasks.
- Implement: execute tasks incrementally.
- Analyze/review: check consistency, gaps and conflicts.

Do not assume command names or flags without checking the installed Spec Kit version.

## 10. Prompt for a new agent task

```text
Read README.md, docs/PROJECT_CONTEXT.md, the relevant architecture/domain
documents and all applicable accepted ADRs before changing files.

Task: [specific task]
Owning module: [module]
Specification: [path]
Allowed scope: [paths/modules]
Out of scope: [explicit exclusions]

Follow the module boundaries, tenant isolation, observability and testing rules.
Do not introduce new infrastructure or change shared contracts without approval.
Inspect existing code before editing.

Implement the smallest complete change. Add/update tests and documentation.
Run the relevant checks. Report:
1. Summary
2. Files changed
3. Decisions/assumptions
4. Tests and exact results
5. Security/concurrency considerations
6. Remaining risks or follow-up tasks
```

## 11. Research agent prompt

```text
Research the requested Chatwoot capability as product behavior.
Use official documentation and, where permitted, inspect the reference repository.
Do not implement code.

Produce:
- User-visible behavior
- Actors and permissions
- Main and alternate flows
- Edge cases
- Data/domain concepts
- Events and external integrations
- Provider limitations
- Open questions
- Source URLs and evidence
- Proposed acceptance criteria

Separate verified facts from assumptions. Do not copy protected assets or code.
