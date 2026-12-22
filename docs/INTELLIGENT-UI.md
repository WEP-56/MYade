# Intelligent UI
MYade's desktop timeline now accepts declarative, native interactive surfaces from its own private MCP server. The desktop preference **MCP → Intelligent UI** is independent of the subagent and design permissions. It is on by default; turning it off revokes the current UI capability and removes both tools from the next native connection.

## Tools
Only two new tools:
- `render_ui({spec:{title,root},update_id?})`: creates a surface in the initiating turn, or replaces an ID issued by that turn. Response is a short acceptance receipt with ID/revision, never the component tree.
- `get_ui_catalog({section?})`: optional compact docs; sections layout, data, interaction, all. Ordinary answers need no catalog call.

Both MCP discovery generations advertise a short instructions field. Tool descriptions include the common vocabulary and one example. The server uses existing private stdio/loopback authentication and current-turn binding; no global MCP config is written.

All **MYade-owned** MCP tools are requested as direct/eager in the five adapters: Codex per-server exposure policy, Claude per-server alwaysLoad and tool metadata, Pi direct exposure, OpenCode native tool list, Antigravity eagerMcpServers. External MCP settings are unchanged. Vendor/model-level restrictions can still defer tools. Codex approves only render_ui/get_ui_catalog at the local display boundary; other provided approvals and design/subagent host gates remain intact. Claude/Antigravity can request explicit vendor approval.

## One-call example
```json
{
  "spec": {
    "title": "Cost estimator",
    "root": {
      "type": "column",
      "children": [
        {"type":"slider","id":"hours","label":"Hours","min":0,"max":100,"value":12},
        {"type":"metric","label":"Estimated cost","text":"$","calc":{"op":"mul","args":[{"ref":"hours"},{"number":30}]}},
        {"type":"bar","title":"Previous jobs","labels":["A","B"],"series":[{"name":"Hours","values":[8,15]}]},
        {"type":"button","label":"Use estimate","action":"submit"}
      ]
    }
  }
}
```
Layout: column, row (max 3 children), card; heading, text, badge, divider, metric; table (click headings to sort); native bar/line charts; input, checkbox, select, slider. text/metric can bind to a field or use bounded pure numeric calc. Optional when:{bind,equals} controls visibility. Buttons reset local fields or stage visible selections in the ordinary composer for human review; no generated button executes a command or automatically sends a message.

The component tree and bounded input state persist in desktop history. Updates preserve compatible inputs in the same turn. Archived surfaces are not permitted to submit; phone clients see only a compact title fallback. No arbitrary HTML, CSS, JavaScript, external images/URLs, native execution, model/API keys, or additional WebView/Node renderer. The Claude adapter still uses its existing SDK bridge. Native rendering uses the pinned MyGo beta.10 controls and chart package; Lobe MyGo's current context-based API is from a different MyGo generation and is not imported wholesale. Open Intelligent UI and A2UI are design/protocol references, not bundled engines.

## Verify
```powershell
go test ./internal/intelligentui ./internal/myademcp ./internal/agenthost ./internal/app -run '^TestIntelligentUI'
$env:MYADE_UI_TEST_PROVIDER='all'
go test ./internal/app -run '^TestIntelligentUILocalCLI$' -count=1 -v
Remove-Item Env:MYADE_UI_TEST_PROVIDER
```
The opt-in CLI test uses actual installed CLI processes with isolated configuration and local scripted model endpoints, not paid models. It checks model-visible UI, design and agent consultation tool definitions, a single render call, its timeline event and the short receipt. UI tester tests render charts, data tables, updates, conditions, editable fields and persistence. These are not claims about every model's willingness to choose the tool or every vendor version.
