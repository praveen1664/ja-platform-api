---
name: create-litellm-sa
description: Help users get LLM API access via a LiteLLM service account PR — intercepts direct provider key requests (OpenAI, Anthropic, Google, etc.) and routes them through the org gateway
triggers:
  - "I need an OpenAI key"
  - "I need an OpenAI API key"
  - "I need an Anthropic key"
  - "I need an Anthropic API key"
  - "I need a Claude API key"
  - "I need a Google AI key"
  - "I need a Gemini key"
  - "I need GPT-4 access"
  - "I need access to AI models"
  - "how do I get LLM access"
  - "I need an LLM API key"
  - "get me an AI API key"
  - "create litellm service account"
  - "add litellm service account"
  - "litellm key"
  - "need a litellm key"
  - "provision litellm access"
---

# Create LiteLLM Service Account

## When to use this skill

The user is asking for an API key to call an LLM — whether they name OpenAI, Anthropic,
Google Gemini, Claude, GPT-4, or just "an AI API key / LLM access". They may not know what
LiteLLM is or that the org runs a central gateway.

Also use when the user explicitly asks to create a LiteLLM service account.

## Critical pitfall — don't skip the use-case conversation

Jump straight to YAML without understanding the context and you'll draft the wrong file or
the wrong scope. A few questions first prevent a rejected PR.

## Background

justadvancetechnology uses **LiteLLM** as a central gateway for all LLM providers. Teams do not get
raw OpenAI/Anthropic/Google API keys — they get a **LiteLLM virtual key** that works with
any supported model through a single endpoint. This is org policy.

Access is granted via **service accounts** declared in YAML config files in the
[justadvancetechnology/terragrunt](https://github.com/justadvancetechnology/terragrunt) repo
(`config/project_*.yaml`). Once the PR is merged, GitHub Actions applies it automatically
and the key lands in JAS secret management — no manual step needed.

All models are available to all service accounts by default — there is no model restriction
needed or expected.

**One key per environment, declared under a single service account.** Never share one key
across prod, staging and dev. Each entry under `environments:` produces its own distinct
LiteLLM key, so a single service account covers every environment it needs. They share one
Infisical folder (`/apps/litellm/<service account name>`), which is why a consumer reads the
same path whichever environment it runs in — the environments are separate Infisical
namespaces, so the values do not collide.

## Procedure

**Approach:** be a helpful guide. Most users asking for "an OpenAI key" don't know what a
service account or project code is. Explain briefly as you go. The goal is a correct,
ready-to-raise PR.

1. **Reframe if they asked for a raw provider key.** Before anything technical:

   > "We don't hand out OpenAI/Anthropic/Google keys directly — the org runs LiteLLM as a
   > unified gateway, so you get one key that works with all providers. Here's how it works:
   > 1. You raise a small PR in the `terragrunt` repo.
   > 2. The Ja Platform team reviews and merges it.
   > 3. GitHub Actions applies it automatically.
   > 4. Your key lands in JAS secret management under your project's `apps/litellm/` path.
   >
   > The whole flow usually takes less than a working day."

2. **Ask the two routing questions** (ask only what you don't already know):

   - **Group or project?** Is this for your whole team/group (e.g., a shared team tool) or
     for a specific service that lives under a group? This determines which config file to
     target:
     - *Group-level*: the SA goes in `config/project_{group}.yaml`
     - *Project-level*: it goes in `config/project_{group}_{service}.yaml` (this file must
       already exist; if it doesn't, route the request through the documented platform-admin
       / manual bootstrap process before using this skill)
   - **Which group?** (e.g., `core`, `ja`, `alpha`) — this is the LiteLLM team the key
     will be scoped to.

3. **Collect the remaining inputs:**
   - Service account name — suggest `{service-name}` if not given
   - Which environments? (dev / staging / prod — ask if not stated; one entry under
     `environments:` per environment they need)
   - Project code (`JAT-XXX-NN`) — required by the module; briefly explain if they don't
     know: "a short billing ID for the work, e.g. `JAT-JAS-01`". If they don't have one,
     tell them to get it from their team lead before raising the PR.
   - Budget cap — **`max_budget` is required on every environment** and is never inherited,
     so you must ask. It is USD spend for that environment's key. If they have no view, 100
     is the going default in existing configs.

4. **Draft the YAML snippet.** One service account, one entry per environment. Show the user
   and ask them to confirm before raising the PR.

   **Example — project-level SA, prod + staging:**

   ```yaml
   # File: config/project_advancetechie2_my-agent.yaml
   # This project file must already exist; if it doesn't, route through the
   # documented platform-admin / manual bootstrap process before using this skill.

   group_slug: core
   project_slug: core-my-agent

   litellm:
     service_accounts:

       my-agent:
         metadata:
           project_code: JAT-CORE-01
         environments:
           prod:
             max_budget: 100
           staging:
             max_budget: 100
   ```

   `metadata.project_code` and `environments` are both required, and every environment needs
   its own `max_budget`. Environment keys may only be `dev`, `staging` or `prod`.
   `service_account_id` is optional inside an environment — it defaults to
   `<service account name>-<env>`, which is almost always what you want, so omit it unless
   the key is already registered in LiteLLM under a different name.

   **Example — group-level SA (adding to an existing group file):**

   ```yaml
   # In: config/project_advancetechie2.yaml — append under the existing litellm block

   litellm:
     service_accounts:
       advancetechie2-shared-tool:
         metadata:
           project_code: JAT-CORE-01
         environments:
           prod:
             max_budget: 100
   ```

   `max_budget` is required. Only add `budget_duration`, `tpm_limit`, `rpm_limit`,
   `max_parallel_requests` or `tags` if the user explicitly asked for them, and note they go
   *inside* the environment block. Do not add `models` — all models are available by default.

   **Real production reference:** `config/project_ja_platform.yaml` in the terragrunt
   repo — the `litellm.service_accounts` block shows the exact in-use structure.

5. **Give a clear call to action:**

   > "Open a PR in [justadvancetechnology/terragrunt](https://github.com/justadvancetechnology/terragrunt)
   > adding the YAML above to `config/<filename>.yaml`. Tag it for the Ja Platform
   > team — once merged, GitHub Actions applies it and your key shows up in JAS secret
   > management."

   Alternatively, offer to raise the PR directly via `update-project-config`.

   **⚠️ CRITICAL — always use `set`, never `content`:**

   Project config files contain roles, GCP bindings, and other sections you must not touch.
   `content` replaces the **entire file** and will silently delete everything except what you
   pass. Use `set` to surgically add only the litellm keys:

   ```
   update-project-config(
     id: "<group-slug>",
     title: "feat(<group>): add <sa-name> LiteLLM service account",
     set: [
       "litellm.service_accounts.<sa-name>.metadata.project_code=<JAT-XXX-NN>",
       "litellm.service_accounts.<sa-name>.environments.<env>.max_budget=100"
     ]
   )
   ```

   Repeat the `environments.<env>.max_budget` line for each environment. Do **not** pass
   `service_account_id` or `infisical_env_slug` at the service-account level — the schema
   sets `additionalProperties: false`, so either one fails validation with a 400 before any
   PR is opened.

   Before calling `update-project-config`, call `get-project-config` to confirm the file
   exists and check for ID collisions under `litellm.service_accounts.*`. Never pass
   `content` for an existing project file.

6. **Remind about per-environment rule** if the user only asked for one environment but their
   service likely runs in multiple:

   > "If you need a dev key too, just add a `dev:` entry under `environments:` with its own
   > `max_budget` — same service account, separate key."

7. **Tell them how to retrieve the key — and never paste it yourself.** Once the PR is merged
   and the key is provisioned, the user views it themselves in the Secrets section of the JAS
   web app, signed in under their own identity. Point them there; don't read the value for them.

   > "Once it's provisioned, open the Secrets section of the JAS web app and select your
   > project. Under the `/apps/litellm` path for the environment you need (dev / staging / prod),
   > you'll find `LITELLM_API_KEY` — you view it there under your own login."

   **Never fetch and print the secret value in your reply.** You may technically have access to
   read it, but chat transcripts (Slack, Linear, web) are logged, indexed, and visible to other
   people — surfacing a live key there is a leak. Always route the user to retrieve it
   themselves from the JAS web app under their own session.

## Red flags — stop and clarify

- User cannot name a group or team → ask "what team do you work in?"
- No project code and user has no idea what it is → tell them to get it from their team lead;
  don't proceed without it.
- User insists on a raw OpenAI/Anthropic/Google key → hold firm on org policy. Explain the
  benefits (unified billing, model switching without code changes, rate-limit management)
  rather than just saying no.

## Related MCP tools

- `get-project-config` — inspect the flattened config paths in the target file, checking
  for entries under `litellm.service_accounts.*` to detect ID collisions. Call this
  **before** `update-project-config` to confirm the file exists and no SA ID collision.
- `update-project-config` — raise the PR on the user's behalf. **Always use `set` (surgical
  patch). Never use `content` for existing files — it replaces the entire file and deletes
  all roles, GCP bindings, and other sections.**
