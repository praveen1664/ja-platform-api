---
name: read-notion-runbook
description: Fetch and read the contents of a Notion runbook link shared in a conversation
triggers:
  - "notion.so/"
  - "check the runbook"
  - "follow the runbook"
  - "read the runbook"
  - "open the runbook"
  - "what does the runbook say"
  - "Runbook:"
---

# Read Notion Runbook

## When to use this skill

A message (e.g. in a Slack thread, alert, or ticket) contains a link to a
Notion page — typically an operational runbook, such as
`https://www.notion.so/<workspace>/<Title>-<page-id>`. The user wants that
runbook followed, summarized, or referenced to resolve the current request.

This skill is about *resolving links found in the conversation*, not about
searching Notion.

## Procedure

1. **Extract the Notion URL** from the conversation (message text, alert
   payload, ticket description, etc.). There may be more than one — resolve
   all of them if the request depends on multiple runbooks.

2. **Call `get-notion-page`** with the `url` parameter set to the exact link.
   This returns the page's full text content (`text`), recursively
   flattened from all nested blocks (toggles, lists, etc.).

3. **Handle errors:**
   - `400` — the URL didn't contain a recognizable Notion page ID. Double
     check you copied the full link (including the trailing page ID).
   - `404` — the page exists but has not been shared with the JAS Notion
     integration, or does not exist. Tell the user:
     > "I can't access that Notion page — it may not be shared with the JAS
     > Notion integration. Ask a workspace admin to share it with the
     > integration, or share the runbook text directly."
   - `501` — the Notion integration isn't configured on this JAS deployment.
     Tell the user runbook fetching isn't currently available.

4. **Follow the runbook's instructions** using the returned `text` as the
   source of truth for the procedure. Treat it as read-only context. If the
   runbook describes steps that require other JAS tools (e.g. checking app
   status, restarting a deployment), use the appropriate MCP tools for
   those steps.

5. **Cite the source** briefly when reporting back (e.g. "Per the linked
   runbook: <title>"), but don't dump the entire raw page text into the
   response unless asked — summarize the relevant part  — or, if following
   a procedure on a runbook due to an alert or incindent, simply cite steps
   taken instead.

## Related MCP tools

- `get-notion-page` — resolves any Notion page URL to its full plain-text
  content (read-only; requires the page to be shared with JAS's Notion
  integration)
