# Engineering Guide: Backend & Frontend

> **Core principle:** Solving the immediate task is not enough. Every change must leave the code simple, predictable, and observable, with clear ownership and stage boundaries that make the next bug or latency spike easy to locate.

This guide is language-agnostic. Apply each rule using the idioms of the language and framework in use; never import patterns from another ecosystem to satisfy it.

**When rules conflict, follow this order:**

1. The user's explicit request
2. Security and data integrity (§5, §7): if a request would break these, stop and say so
3. The project's documented and established conventions
4. This guide

---

## 1. Project Facts

<!-- Keep this current. -->

| Task | Command (from the repo root) |
|------|---------|
| Install dependencies | `wails3 task install` |
| Run the app with hot reload | `wails3 task dev` |
| Run without a window, on http://localhost:8080 | `wails3 task serve` |
| Test (all) | `wails3 task test` |
| Test (single, backend) | `go test ./internal/products -run TestListPages` |
| Test (browser only) | `wails3 task test:e2e` |
| Format | `gofmt -w .` |
| Lint and type check | `wails3 task check` |
| Build | `wails3 task build` (output in `bin/`) |
| Build the installer | `wails3 task build:installer` (on Windows, needs [NSIS](https://nsis.sourceforge.io)) |
| Build a release for GitHub | `wails3 task release VERSION=1.0.0` (tests, sets the version, builds the installer, and makes a commit and a tag) |
| Create a migration | Add `internal/database/migrations/NNNN_name.sql`; it is applied when the app starts |
| Regenerate code or API client | `wails3 task generate`, after changing a migration, a query or the API contract |

- **Never edit by hand:** `internal/store`, `frontend/src/contract`, `frontend/dist`, `go.sum`, `frontend/package-lock.json`.
- **Read before coding:** [docs/architecture.md](docs/architecture.md) (structure, domains, who may import what, how to add a domain) and [docs/conventions.md](docs/conventions.md) (setup, data, API, texts, styles, keyboard, logs). Document what is specific to this project there, not here.

---

## 2. How to Work

**Before coding**
- Read the relevant docs and the code you will touch. Docs may be stale: the code shows what *is*, the docs show what was *intended*. Report mismatches that matter.
- Look for an existing helper, component, or pattern before writing a new one.
- If an ambiguity would change the API, the data model, or user-visible behavior, ask. Otherwise choose the simplest option and state the assumption.

**While coding**
- Keep the diff scoped to the task. Report unrelated problems instead of fixing them silently.
- Fix root causes, not symptoms. Do not weaken a test, type, or lint rule to make a check pass.
- Do not add a dependency when the standard library or an existing one is enough. If one is needed, explain why.

**Ask first before**
- Deleting data, running destructive migrations, or touching a shared or production environment.
- Breaking a public API or changing authentication or authorization behavior.
- Committing, pushing, or deploying, unless already requested.

**When finishing**
- Run the format, lint, type check, test, and build steps relevant to what you touched.
- Report what changed, what you verified, and what you could not verify. Never claim a check passed without running it.

---

## 3. Simplicity & Structure

- **Prefer plain functions for stateless logic.** Do not invent a `Manager`, `Service`, or `Helper` that owns nothing.
- **Avoid both extremes:** chains of wrappers that only forward calls, and large units that mix I/O, validation, state changes, and presentation.
- **Let functions read top to bottom like a pipeline.** Split by responsibility, not to reach a line count.
- **Abstract when there is a reason today:** a second real implementation, or a real boundary such as the network, storage, or time. A little duplication is cheaper than the wrong abstraction.
- **No speculative generality:** no unused parameters, flags, or extension points.
- **Minimize mutable state.** Keep it local, with a single owner. Do not modify inputs unless that is the documented purpose.
- **Make invalid states hard to represent.** Prefer one explicit state over several booleans that can contradict each other.
- **Name things after the domain,** and use the same term in the database, API, and UI.
- **Comment the *why*:** invariants, trade-offs, ownership, locking rules, external quirks, and the failure modes callers depend on. Do not restate the code.

---

## 4. Architecture & Boundaries

- **Dependencies point inward.** Business rules do not depend on HTTP, the database, or the UI framework. In a small CRUD path, do not add layers only for ceremony.
- **Keep the edges thin.** Handlers and controllers decode, call the logic, and encode. UI components render and forward events.
- **Separate deciding from doing:**
  1. **Gather:** read the inputs.
  2. **Decide:** validate and plan, without side effects.
  3. **Apply:** persist, call, publish, or render.
- **Keep decisions next to the data they inspect,** instead of pulling fields out into every caller.
- **Do not reach through objects** (`a.b.c.doWork()`). Ask the direct collaborator for what you need.
- **Decouple side effects from the core.** When core logic must trigger logging, metrics, or events, inject a minimal hook instead of depending on those systems.
- **Compute a plan once and pass it forward,** instead of recomputing it at each step.
- **Pass dependencies explicitly.** Avoid hidden globals and work that runs on import or initialization.
- **One source of truth per fact.** Derive the rest. If you must store a copy or cache it, define who invalidates it.

---

## 5. Contracts & Data

**API between backend and frontend**
- The contract lives in one place (schema, spec, or shared types). Generate clients and types from it where the project supports it.
- Validate at every trust boundary. Frontend validation is for user experience; **backend validation is the one that counts.**
- Use one error shape across the API: a stable machine-readable code, a safe message, and field details when relevant. The UI branches on the code, never on the message text.
- Prefer additive changes. Assume old clients keep running during and after a deploy.
- Paginate or otherwise bound every list that can grow.
- Be explicit about time zones, units, currency, and missing vs. empty values. Never use binary floating point for money.

**Persistence**
- Enforce invariants in the database too (constraints, unique and foreign keys), not only in code.
- Keep transactions short, and never make remote calls inside one.
- Every schema change is a versioned migration. For breaking changes: expand, migrate the data, then contract in a later deploy.
- Avoid one query per item in a loop. Check that new queries on large tables can use an index.

---

## 6. Errors, Resilience & Observability

> **Golden Rule:** If a profiler or trace later reports *"this operation takes 1000ms"*, the code structure must immediately reveal **which stage** spent the time (I/O, parsing, database, remote call, computation, rendering) without having to dissect a giant function first.

> **Fault Isolation (Aircraft Principle):** A single broken subsystem must not bring the whole system down. Contain failures at component boundaries, surface them loudly, and keep unrelated subsystems flying in a degraded but safe state.

- **Fail before mutating.** Validate first. If an operation fails midway, leave the previous state intact, roll back, or make it safe to resume.
- **Never swallow errors.** Handle them, or propagate them with context (operation, identifier) while preserving the original cause. Log each error once, where it is handled.
- **Separate expected failures** (invalid input, not found, conflict) **from defects.** Users get a clear, safe message; internal details go to the logs.
- **Every remote call has a timeout,** and cancellation propagates through the whole call chain.
- **Retry only transient failures of idempotent operations,** with a limit, backoff, and jitter.
- **Fail fast inside a unit, isolate between units.** A broken optional integration, background job, or UI section disables only itself.
- **Degrade visibly, never silently.** Record which subsystem failed, why, and what is degraded. Never fake health.
- **Optional dependencies stay optional:** define an explicit fallback for when they are missing or failing.
- **Time the critical stages,** so telemetry shows the same stages the code does.
- **Use structured logs** with a request or trace ID that follows the operation across services. Avoid high-cardinality metric labels such as user IDs.

---

## 7. Security

- **Check authentication and authorization on the server for every request,** including whether this user may access this specific record. Hiding a button is not access control.
- **Treat all external input as untrusted:** requests, files, webhooks, third-party responses, URLs, and browser storage.
- **Use parameterized queries and context-aware output escaping.** Never build SQL, shell commands, or HTML by concatenating input.
- **Keep secrets out of code, logs, errors, and version control.** Anything shipped to the browser is public.
- **Do not log** credentials, tokens, or unnecessary personal data.
- **Use established libraries** for cryptography, sessions, and password hashing.
- **Default to least privilege** for database users, tokens, CORS, and service permissions.

---

## 8. Backend

- **Every resource has one owner** that releases it: connections, files, subscriptions, timers, background tasks. Cleanup also runs on error paths and is safe to repeat. Nothing can be created or handed out after its owner has closed.
- **Every concurrent task has an owner,** a way to stop, and somewhere to report its error. No fire-and-forget work.
- **Bound everything:** queues, pools, concurrency, request sizes, caches.
- **Protect shared state** with one clear strategy. Keep critical sections small, and never hold a lock during I/O or while calling foreign code.
- **Keep instances disposable.** Do not rely on local memory or disk for state that must survive a restart or be shared across instances.
- **Shut down gracefully:** stop accepting work, finish or cancel what is in flight, then release resources.
- **Assume duplicate delivery.** Webhooks, queue consumers, and scheduled jobs must be idempotent.
- **Validate configuration at startup** and fail with a message naming the missing or invalid value.

---

## 9. Frontend

**State**
- Keep state as close as possible to where it is used. Lift it or make it global only when it is truly shared.
- Treat server data as a cache, not as state you own. Do not copy it into a second store without a reason.
- Put shareable state (filters, tabs, pagination) in the URL. Never put sensitive data there.
- Compute derived values instead of synchronizing them with effects.

**Interface**
- Design every async view for **loading, empty, error, and success,** including slow and partial responses.
- Prevent double submission, and ignore or cancel stale responses. Preserve user input after an error.
- Use optimistic updates only when a rollback is implemented.
- Reuse the design system's components and tokens before adding new styles.
- Clean up listeners, timers, and subscriptions when the view goes away.

**Accessibility** (part of "done", not an extra)
- Use semantic HTML first; add ARIA only when no native element fits.
- Everything works with a keyboard, focus is visible and managed, inputs have labels, and color is never the only signal.
- Support small screens, zoom, long text, and reduced motion.

---

## 10. Performance

- **Measure before optimizing,** and compare before and after. Clarity wins outside proven hot paths.
- **Fix the big things first:** round trips, query count, payload size, and algorithmic complexity usually matter more than micro-optimizations.
- **Backend:** batch I/O, stream large data, and avoid repeated work and unnecessary allocations in measured hot paths.
- **Frontend:** watch bundle size, request waterfalls, image weight, layout shifts, and unnecessary renders. Load on demand what the first view does not need.
- **Add a cache only with** a defined key, size limit, expiry, and invalidation rule. Never let one user's cached data reach another.

---

## 11. Tests

- Every behavior change has a test. Every bug fix has a regression test that fails without the fix.
- Test observable behavior, not implementation details. Refactoring should not break tests.
- Use the cheapest level that gives real confidence:
  - **Unit:** business rules and decisions, without I/O.
  - **Integration:** queries, migrations, and API contracts, against real dependencies when practical.
  - **End to end:** only the few critical user journeys.
- Cover failures as well as the happy path: invalid input, missing permissions, timeouts, duplicates, and concurrency.
- Keep tests deterministic: control time and randomness, and wait for conditions instead of sleeping.
- In UI tests, find elements the way users do: by role, label, or text.

---

## 12. Final Checklist

1. Does the diff contain only what the task needs, with no dead code or stale references?
2. Can any wrapper, flag, or duplicated state be removed, or two paths share the same logic?
3. If it fails midway, is the state still valid and the error visible?
4. If it takes 1000ms in production, is it obvious which stage is responsible?
5. If one independent subsystem fails, is it contained and reported while the rest keeps working?
6. Is input validated, and access authorized, on the server?
7. Do old clients and existing data keep working during the deploy?
8. Is everything opened also closed, and everything that can grow also bounded?
9. Does the UI handle loading, empty, and error states, and work with a keyboard?
10. Do the tests cover the new behavior and its main failure?
11. Did you run the relevant checks, and report anything you could not verify?
