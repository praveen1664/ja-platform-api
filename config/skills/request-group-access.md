---
name: request-group-access
description: Route the user to the Platform Access Request bot for role/group membership requests
triggers:
  - "add me to role_"
  - "add me to the group"
  - "add me to the team"
  - "grant me role_"
  - "I need access to the group"
  - "give me access to the group"
  - "add to group"
  - "join the group"
  - "join the team"
  - "request access to role"
  - "I need to be added to"
---

# Request Group Access

## When to use this skill

The user wants to be added to (or have someone else added to) a JAS role or
Okta group. Examples:

- "Can you add me to `role_alpha_lima_devops`?"
- "I need access to the Core group."
- "Add @someone to the lima team."
- "How do I join the Ja platform group?"

This is NOT the same as `grant-repo-access`. `grant-repo-access` adds a
*repo* to a group's allowed list (editing project YAML). THIS skill handles
adding a *person* to a group (Okta/Google Workspace membership), which JAS
does not manage directly.

## Procedure

Respond with exactly this message, adapted lightly to the user's tone if
needed but keeping the substance and link intact:

> Group/role memberships are handled by the `@platform-access-request` bot
> in Slack — not by JAS. Ping `@platform-access-request` with your request
> and it'll guide you through the approval flow.
>
> Full guide: <https://www.notion.so/justadvancetechnology/Platform-Access-Request-Slack-Bot-User-Guide-31f360fc38d080ee930acbe5765d11a1|Platform Access Request — User Guide>

Do NOT attempt any tool calls. Do NOT open a PR. This skill is purely
informational — its job is to redirect the user to the correct place.

## Related MCP tools

None — this skill deliberately performs no platform actions.
