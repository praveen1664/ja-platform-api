# JAS Skills

Each `*.md` file in this directory is a platform skill — a procedural
playbook the AI agent follows to handle domain-specific requests.

Format: YAML frontmatter + Markdown body. See
`docs/superpowers/specs/2026-04-13-skills-system-design.md` in the
ja-platform-agents repo for the full specification.

Minimum required frontmatter:

    ---
    name: my-skill
    description: One-line summary
    triggers:
      - "trigger phrase"
    ---

Body MUST contain `## When to use this skill` and `## Procedure` headings.

## Conventions

- No secrets, tokens, or credentials in skill bodies (enforced by CI).
- Skill names use lowercase-with-dashes and match the filename.
- Skills describe procedures; let MCP tools handle runtime state lookups.
