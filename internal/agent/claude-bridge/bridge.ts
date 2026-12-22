import { getSessionInfo, getSessionMessages, query, type Query, type CanUseTool, type SDKUserMessage, type EffortLevel, type SDKResultMessage } from "@anthropic-ai/claude-agent-sdk"
import { isAbsolute, join, relative } from "node:path"
import { lstat, open as openFile, realpath } from "node:fs/promises"
import { homedir } from "node:os"
import { createInterface } from "node:readline"
import { PassThrough } from "node:stream"
import { randomUUID } from "node:crypto"

type Server = { name: string, directTools?: boolean } & (
  | { type?: "stdio", command: string, args?: string[], env?: Record<string,string> }
  | { type: "http" | "sse", url: string, headers?: Record<string,string> }
)
type ImageLimits = { count: number, base64Chars: number }
type Open = { resume?: string, imageLimits: ImageLimits, cli: string, cwd: string, catalog: boolean, consult?: boolean, servers: Server[] | null }
type Prompt = { text: string, images?: { mimeType: "image/jpeg" | "image/png" | "image/gif" | "image/webp", data: string }[], model: string, effort: EffortLevel | null, mode: "default" | "plan" }
type Turn = {
  id: number, uuid: ReturnType<typeof randomUUID>, sent: boolean, cancelled: boolean, streamed: boolean, hasText: boolean
  apiError?: string, retry?: string, limit?: string
  inputTokens?: number, outputTokens?: number, model?: string
  measured?: { input: number, output: number }
  plans?: Map<string, string>
  steers?: Set<string>
  images?: Set<string>
}

// A bridge owns one Query. Keep its input open between prompts, including while
// the SDK is waiting for a permission reply on the same stdio connection.
const input = new PassThrough({ objectMode: true })
let session: Query
let turn: Turn | undefined
let nextApproval = 0
type Reply = boolean | { answers: Record<string, string> }
const pending = new Map<string, (result: Reply) => void>()

function write(message: object) {
  process.stdout.write(JSON.stringify({ jsonrpc: "2.0", ...message }) + "\n")
}
function fail(id: number, message: string) {
  write({ id, error: { code: -32000, message } })
}
function finish(t: Turn, error?: string) {
  if (turn !== t) return
  turn = undefined
  for (const reply of pending.values()) reply(false)
  write({ id: t.id, result: { cancelled: t.cancelled, failure: t.cancelled ? undefined : error } })
}

const causes: Record<string,string> = {
  rate_limit: "请求限流", overloaded: "服务过载", authentication_failed: "身份验证失败",
  billing_error: "计费或余额异常", account_on_hold: "账号已暂停", verification_required: "需要验证账号",
  invalid_request: "请求无效", model_not_found: "模型不可用", server_error: "服务端错误",
  cloud_credential_error: "云服务凭据异常", max_output_tokens: "达到输出长度上限",
  oauth_org_not_allowed: "组织不允许此登录方式", unknown: "请求失败",
  error_max_turns: "达到最大回合数", error_max_budget_usd: "达到预算上限",
  error_max_structured_output_retries: "结构化输出重试已耗尽", error_during_execution: "执行失败",
}
function apiCause(status: number | null | undefined, kind: string) {
  return [status && "HTTP " + status, causes[kind] || kind].filter(Boolean).join(" · ")
}
function retry(t: Turn, info: { attempt: number, max_retries: number, retry_delay_ms: number, error_status: number | null }, kind: string) {
  t.retry = apiCause(info.error_status, kind)
  const delay = Math.ceil(info.retry_delay_ms / 1000)
  const progress = "第 " + info.attempt + "/" + info.max_retries + " 次重试"
  write({ method: "status", params: { text: [t.retry, progress, delay > 0 && "等待 " + delay + " 秒"].filter(Boolean).join(" · ") } })
}
function failure(t: Turn, m: SDKResultMessage) {
  const parts = m.subtype === "success"
    ? [m.api_error_status ? "HTTP " + m.api_error_status : t.retry, t.apiError, m.result?.trim()]
    : [causes[m.subtype], ...(m.errors ?? []), t.apiError, t.retry]
  const details: string[] = []
  for (const part of parts) {
    if (!part || details.some(detail => detail.includes(part))) continue
    details.push(part)
  }
  if (!details.length && t.limit) details.push(t.limit)
  return "Claude Code · " + (details.join(" · ") || "请求失败，服务未返回错误详情")
}

const canUseTool: CanUseTool = async (tool, args, { signal, toolUseID, title, description }) => {
  const deny = { behavior: "deny", message: "Permission denied by MYade" } as const
  const active = turn
  if (!active || active.cancelled || signal.aborted) return deny
  const id = "approval-" + ++nextApproval
  const result = await new Promise<Reply>(resolve => {
    const abort = () => {
      write({ method: "withdraw", params: { id } })
      reply(false)
    }
    const reply = (ok: Reply) => {
      pending.delete(id)
      signal.removeEventListener("abort", abort)
      resolve(ok)
    }
    pending.set(id, reply)
    signal.addEventListener("abort", abort, { once: true })
    // Some CLI versions omit the plan from canUseTool. Keep the preview
    // separate so we never change the input being authorized.
    const plan = tool === "ExitPlanMode" ? active.plans?.get(toolUseID) : undefined
    write({ method: "approve", id, params: { tool, args, plan, title, description } })
  })
  if (turn !== active || active.cancelled || signal.aborted || !result) return deny
  if (tool === "AskUserQuestion") {
    if (typeof result !== "object" || !result.answers) return deny
    return { behavior: "allow", updatedInput: { ...args, answers: result.answers } }
  }
  if (result !== true) return deny
  if (tool === "ExitPlanMode") {
    const mode = await session.setPermissionMode("default")
    if (active.cancelled || signal.aborted || (mode && mode.mode !== "default")) return deny
  }
  return { behavior: "allow", updatedInput: args }
}

const uuidRE = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i
async function verifiedSession(cwd: string, id: string) {
  if (!uuidRE.test(id)) throw new Error("invalid id")
  const info = await getSessionInfo(id, {dir: cwd})
  if (!info || info.sessionId !== id || info.archived ||
      (info.cwd && relative(cwd, info.cwd) !== "")) throw new Error("session unavailable")
  return info
}

// getSessionInfo can synthesize cwd from the requested directory and the
// SDK projection drops metadata flags. Verify the actual envelopes in just
// this file (Paseo claude/project-dir.ts encoding); never search other dirs.
async function transcriptScope(cwd: string, id: string) {
  const base = process.env.CLAUDE_CONFIG_DIR || join(homedir(), ".claude")
  if (!uuidRE.test(id) || !isAbsolute(base) || /^[\\/]{2}/.test(base)) throw new Error("invalid scope")
  const canonical = await realpath(cwd)
  const key = canonical.replace(/[^a-zA-Z0-9]/g, "-")
  if (key.length > 200) throw new Error("ambiguous project")
  const path = join(base, "projects", key, id + ".jsonl")
  if (relative(path, await realpath(path)) !== "") throw new Error("redirected path")
  if (!(await lstat(path)).isFile()) throw new Error("not a transcript")
  const file = await openFile(path, "r")
  try {
    const st = await file.stat()
    if (!st.isFile() || !st.size || st.size > (32 << 20)) throw new Error("oversized history")
    const data = Buffer.alloc(st.size)
    const {bytesRead} = await file.read(data, 0, st.size, 0)
    if (bytesRead !== st.size || data[st.size-1] !== 10) throw new Error("partial history")
    const visible = new Map<string, boolean>()
    for (let pos = 0; pos < data.length;) {
      const end = data.indexOf(10, pos)
      const e = JSON.parse(data.toString("utf8", pos, end))
      pos = end + 1
      if (e.type !== "user" && e.type !== "assistant") continue
      if (visible.size >= 8192 || !uuidRE.test(e.uuid) || visible.has(e.uuid)) throw new Error("invalid envelope")
      if (e.sessionId !== id || !e.cwd || !isAbsolute(e.cwd) || relative(cwd, e.cwd) !== "") throw new Error("wrong scope")
      visible.set(e.uuid, !(e.isSidechain || e.isSynthetic || e.isMeta || e.noCommandRan || e.toolUseResult))
    }
    return {visible, size: st.size}
  } finally {
    await file.close()
  }
}

// getSessionMessages follows parentUuid on the main transcript. Never open a
// Query just to read history, or forward raw tool, thought or account data.
async function history({cwd, resume, anchor, limit}: {cwd: string, resume: string, anchor: string, limit: number}) {
  const scope = await transcriptScope(cwd, resume)
  const before = await verifiedSession(cwd, resume)
  if (!before.cwd || !isAbsolute(before.cwd) || !uuidRE.test(anchor) || scope.size !== before.fileSize) throw new Error("invalid history")
  const messages = await getSessionMessages(resume, {dir: cwd, limit: 8193})
  const after = await verifiedSession(cwd, resume)
  if (!after.cwd || after.cwd !== before.cwd || messages.length > 8192 || before.fileSize !== after.fileSize || before.lastModified !== after.lastModified)
    throw new Error("unstable history")
  type Row = {id: string, userText: string, assistantText: string, status: string}
  const rows: Row[] = []
  const seen = new Set<string>()
  let row: Row | undefined
  let remaining = 4 << 20
  for (const m of messages) {
    if (m.session_id !== resume || !uuidRE.test(m.uuid) || seen.has(m.uuid)) throw new Error("unbound message")
    seen.add(m.uuid)
    if (m.parent_tool_use_id || m.parent_agent_id || m.type === "system") continue
    if (!scope.visible.has(m.uuid)) throw new Error("unexpected message")
    if (!scope.visible.get(m.uuid)) continue
    if (!row && m.uuid !== anchor) continue
    const body = m.message as {role: string, content: unknown, stop_reason?: string, model?: string}
    if (body?.role !== m.type) throw new Error("unexpected role")
    const blocks = Array.isArray(body.content) ? body.content : [{type: "text", text: body.content}]
    if (m.type === "user" && blocks.some(b => b?.type === "tool_result")) continue
    const text = blocks.flatMap(b => b?.type === "text" && typeof b.text === "string" ? [b.text] : []).join("\n")
    remaining -= Buffer.byteLength(text)
    if (remaining < 0) throw new Error("oversized text")
    // As in Paseo, interruptions are explicit status markers, not prompts.
    if (/^\[Request interrupted by user[^\]]*\]$/.test(text.trim())) {
      if (row && row.id !== anchor && row.status === "incomplete") row.status = "interrupted"
      continue
    }
    if (body.model === "<synthetic>" || text.trim() === "No response requested." ||
        /^\s*<(?:system-reminder|command-|local-command-|task-notification|teammate-message|tool-use-error|bash-(?:input|stdout|stderr))/i.test(text)) continue
    if (m.type === "user") {
      if (rows.length >= limit) throw new Error("too many turns")
      if (row && row.status === "incomplete") break
      row = {id: m.uuid, userText: m.uuid === anchor ? "" : text, assistantText: "", status: m.uuid === anchor ? "completed" : "incomplete"}
      rows.push(row)
    } else if (row && row.id !== anchor && row.status !== "interrupted") {
      if (text) row.assistantText += (row.assistantText ? "\n\n" : "") + text
      row.status = body.stop_reason === "end_turn" || body.stop_reason === "stop_sequence" ? "completed" :
        body.stop_reason === "max_tokens" ? "interrupted" : "incomplete"
    }
  }
  if (!rows.length || rows[0].id !== anchor) throw new Error("cursor missing")
  return rows
}

async function open(id: number, params: Open) {
  const servers = Object.fromEntries((params.servers ?? []).map(({name,directTools,...config}) => [name, name === "myade" && directTools ? {...config, alwaysLoad:true} : config]))
  // Never ask the SDK to select "the most recent" session. Verify the exact
  // project-scoped transcript before the query receives input.
  if (params.resume) await verifiedSession(params.cwd, params.resume)
  session = query({
    prompt: input as AsyncIterable<SDKUserMessage>,
    options: {
      pathToClaudeCodeExecutable: params.cli,
      cwd: params.cwd,
      permissionMode: "default",
      systemPrompt: { type: "preset", preset: "claude_code" },
      settingSources: params.catalog ? ["user"] : ["user","project","local"],
      persistSession: !params.catalog,
      ...(params.resume ? {resume: params.resume} : {}),
      strictMcpConfig: params.catalog,
      mcpServers: servers,
      includePartialMessages: true,
      canUseTool,
      ...(params.consult ? {
        // Like Kettu's hidden utility sessions: no filesystem settings,
        // built-ins, third-party MCPs, skills, or persistent session.
        tools: [], skills: [], mcpServers: {}, strictMcpConfig: true,
        settingSources: [], settings: { disableAllHooks: true },
        persistSession: false, maxTurns: 1,
        systemPrompt: "Answer the user's question as a coding consultant using only the supplied text.",
        canUseTool: async () => ({ behavior: "deny" as const, message: "No tools in consultations" }),
      } : {}),
    }
  })
  const models = await session.supportedModels()
  const commands = (await session.supportedCommands().catch(() => [])) ?? []
  write({ id, result: { commands: commands.map(c => ({
    name: c.name, description: c.description, hint: c.argumentHint,
  })), models: models.map(m => ({
    id: m.value, label: m.displayName, efforts: m.supportedEffortLevels ?? [],
  })) } })
  void consume(params).then(() => disconnected(), disconnected)
}

function disconnected(error?: unknown) {
  if (turn) {
    const detail = turn.apiError || turn.retry || (error instanceof Error && error.message.split("\n")[0])
    finish(turn, "Claude Code 连接中断" + (detail ? " · " + detail : ""))
  }
  process.stdout.end(() => process.exit(1))
}

async function consume({imageLimits, resume, catalog, consult}: Open) {
  let nativeID = resume
  for await (const message of session) {
    // Only top-level initialization/results identify the conversation; never
    // bind on a tool's child query or a replayed user message.
    if (!catalog && !consult && ((message.type === "system" && message.subtype === "init") || message.type === "result")) {
      const id = message.session_id
      if (nativeID && id !== nativeID) {
        session.close()
        throw new Error("Claude Code 返回的会话与原会话不符")
      }
      if (id && !nativeID) {
        nativeID = id
        write({method: "nativeSession", params: {id}})
      }
    }
    const t = turn
    if (!t?.sent) continue
    if (message.type === "result") {
      const failed = message.is_error || message.subtype !== "success"
      // SDK usage is per result (main loop), unlike cumulative modelUsage.
      // One MYade turn may span several results when the user steers.
      const u = message.usage
      if (u && Number.isFinite(u.input_tokens) && Number.isFinite(u.output_tokens)) {
        const sum = t.measured ??= { input: 0, output: 0 }
        sum.input += u.input_tokens + (u.cache_creation_input_tokens ?? 0) + (u.cache_read_input_tokens ?? 0)
        sum.output += u.output_tokens
      }
      {
        // Send only counters to the host, not pricing or account metadata.
        // modelUsage spans the whole Query; the host subtracts the previous
        // prompt there and uses measured only when this reading is ambiguous.
        const usage = message.modelUsage ?? {}
        const modelUsage = Object.fromEntries(Object.entries(usage).map(([name, v]) => [name, {
          input: v.inputTokens + (v.cacheCreationInputTokens ?? 0) + (v.cacheReadInputTokens ?? 0),
          output: v.outputTokens, // already includes thinking tokens
        }]))
        const current = usage[t.model ?? ""] ?? (Object.keys(usage).length === 1 ? Object.values(usage)[0] : undefined)
        write({ method: "usage", params: {
          promptId: t.uuid, modelUsage,
          contextUsed: (t.inputTokens ?? 0) + (t.outputTokens ?? 0), contextWindow: current?.contextWindow,
          recorded: t.measured && { ...t.measured, total: t.measured.input + t.measured.output, split: true },
        } })
      }
      if (!failed && !t.hasText && message.subtype === "success" && message.result && !t.cancelled)
        write({ method: "text", params: { text: message.result } })
      // A next-priority input may fold into this result or be consumed
      // immediately afterwards. Keep the same MYade turn open for both.
      if (t.steers?.size && !t.cancelled) {
        for (const uuid of message.user_message_uuids ?? []) t.steers.delete(uuid)
        if (message.user_message_uuid) t.steers.delete(message.user_message_uuid)
        if (t.steers.size && !failed && message.user_message_uuid) {
          t.hasText = t.streamed = false
          continue
        }
        if (t.steers.size) session.close()
      }
      if (!failed && !t.cancelled && nativeID && !t.steers?.size) {
        const id = message.user_message_uuids?.at(-1) ?? message.user_message_uuid ?? t.uuid
        if (uuidRE.test(id)) write({method: "nativeTurn", params: {id}})
      }
      finish(t, failed ? failure(t, message) : undefined)
      continue
    }
    if (t.cancelled || ("parent_tool_use_id" in message && message.parent_tool_use_id)) continue
    if (message.type === "system") {
      switch (message.subtype) {
        case "api_retry": retry(t, message, message.error); break
        case "status":
          if (message.status === "compacting") write({ method: "status", params: { text: "正在压缩上下文" } })
          else if (message.compact_result === "failed")
            write({ method: "notice", params: { text: "上下文压缩失败 · " + (message.compact_error || "未知错误") } })
          else write({ method: "status", params: { text: "工作中" } })
          break
        case "compact_boundary":
          write({ method: "notice", params: { text: "上下文已压缩" } })
          break
      }
    } else if (message.type === "rate_limit_event") {
      const r = message.rate_limit_info
      if (r.status === "allowed") {
        if (t.limit) write({ method: "status", params: { text: "工作中" } })
        t.limit = undefined
      } else {
        const hint = r.status === "rejected" ? "已达到用量限制" : "用量接近上限"
        const text = r.resetsAt ? hint + " · " + new Date(r.resetsAt * 1000).toLocaleString("zh-CN") + " 重置" : hint
        if (text !== t.limit) write({ method: r.status === "rejected" ? "status" : "notice", params: { text } })
        t.limit = text
      }
    } else if (message.type === "tool_progress") {
      write({ method: "tool", params: { id: message.tool_use_id, name: message.tool_name, status: "running" } })
      if (message.subagent_retry) retry(t, message.subagent_retry, message.subagent_retry.error_category)
    } else if (message.type === "stream_event") {
      const e = message.event
      if (e.type === "message_start") {
        const u = e.message.usage
        t.model = e.message.model
        t.inputTokens = u.input_tokens + (u.cache_creation_input_tokens ?? 0) + (u.cache_read_input_tokens ?? 0)
        t.outputTokens = u.output_tokens
        t.streamed = false
        t.retry = t.apiError = undefined
        write({ method: "status", params: { text: "正在生成回复" } })
      }
      if (e.type === "message_delta") t.outputTokens = e.usage.output_tokens
      if (e.type === "content_block_start" && e.content_block.type === "thinking")
        write({ method: "status", params: { text: "思考中" } })
      if (e.type === "content_block_delta" && e.delta.type === "text_delta" && e.delta.text) {
        t.streamed = t.hasText = true
        write({ method: "text", params: { text: e.delta.text } })
      }
    } else if (message.type === "assistant") {
      if (message.error) {
        const text = message.message.content.flatMap(b => b.type === "text" ? [b.text] : []).join("\n")
        t.apiError = [causes[message.error] ?? message.error, text].filter(Boolean).join(" · ")
        write({ method: "status", params: { text: t.apiError } })
        continue
      }
      for (const block of message.message.content) {
        if (block.type === "text" && !t.streamed) {
          t.hasText = true
          write({ method: "text", params: { text: block.text } })
        } else if (block.type === "tool_use") {
          if (block.name === "ExitPlanMode") {
            const plan = (block.input as { plan?: unknown } | null)?.plan
            if (typeof plan === "string") (t.plans ??= new Map()).set(block.id, plan)
          }
          const input = block.input as Record<string, unknown> | null
          const args = Object.fromEntries(["command", "path", "file_path", "pattern", "query", "url", "description"]
            .flatMap(key => typeof input?.[key] === "string" ? [[key, (input[key] as string).slice(0, 2500)]] : []))
          write({ method: "tool", params: { id: block.id, name: block.name, status: "running", args } })
        }
      }
    } else if (message.type === "user" && Array.isArray(message.message.content)) {
      for (const block of message.message.content) {
        if (block.type !== "tool_result" || ("isReplay" in message && message.isReplay)) continue
        let output = ""
        if (typeof block.content === "string") output = block.content.slice(0, 4000)
        else if (Array.isArray(block.content)) {
          for (const part of block.content) {
            if (output.length >= 4000) break
            if (part.type === "text") output += (output ? "\n" : "") + part.text.slice(0, 4000 - output.length)
          }
        }
        write({ method: "tool", params: { id: block.tool_use_id, status: block.is_error ? "failed" : "completed", output } })
        if (block.is_error || !block.tool_use_id || !Array.isArray(block.content) || ("isReplay" in message && message.isReplay)) continue
        // One JSONL notification per image, never stringify the whole tool
        // result. Send one extra item for Go's visible overflow indication.
        const seen = t.images ??= new Set<string>()
        for (const [index, part] of block.content.entries()) {
          if (seen.size > imageLimits.count) break
          if (part?.type !== "image" || part.source?.type !== "base64") continue
          const { media_type: mime, data } = part.source
          const key = block.tool_use_id + ":" + index
          if (seen.has(key) || typeof data !== "string") continue
          seen.add(key)
          // Keep oversized payloads off the wire, but signal an unavailable attachment.
          const fits = data.length <= imageLimits.base64Chars
          write({ method: "toolImage", params: { promptID: t.uuid, id: block.tool_use_id, index, mime, data: fits ? data : "" } })
        }
      }
    }
  }
}

function userInput(uuid: Turn["uuid"], params: Pick<Prompt, "text" | "images">): SDKUserMessage {
  return {
    type: "user", uuid, session_id: "", parent_tool_use_id: null,
    message: { role: "user", content: params.images?.length ? [
      { type: "text", text: params.text },
      ...params.images.map(({mimeType, data}) => ({
        type: "image" as const,
        source: {type: "base64" as const, media_type: mimeType, data},
      })),
    ] : params.text },
  }
}

let previous: Pick<Prompt, "model" | "effort"> | undefined
async function prompt(id: number, params: Prompt) {
  if (turn) return fail(id, "Claude Code 正忙")
  const t: Turn = { id, uuid: randomUUID(), sent: false, cancelled: false, streamed: false, hasText: false }
  turn = t
  try {
    const mode = await session.setPermissionMode(params.mode)
    if (mode && mode.mode !== params.mode) return finish(t, "Claude Code 拒绝切换权限模式")
    if (params.model !== (previous?.model ?? "")) await session.setModel(params.model || undefined)
    if (params.effort !== (previous?.effort ?? null)) await session.applyFlagSettings({ effortLevel: params.effort })
    previous = { model: params.model, effort: params.effort }
    if (t.cancelled) return finish(t)
    t.sent = true
    input.write(userInput(t.uuid, params))
    write({ method: "steerReady", params: { id: t.uuid } })
  } catch (error) {
    // A partial settings change would make the next turn's defaults ambiguous.
    const detail = error instanceof Error ? error.message.split("\n")[0] : ""
    finish(t, "Claude Code 无法应用回合设置，请新建会话" + (detail ? " · " + detail : ""))
    session.close()
  }
}

async function dispatch(line: string) {
  const { id, method, params, result } = JSON.parse(line)
  switch (method) {
    case "history":
      try { write({id, result: await history(params)}) }
      catch { fail(id, "Claude Code 历史记录不可用") }
      break
    case "open":
      try { await open(id, params) }
      catch (error) {
        fail(id, String(error).includes("too old to read MCP servers")
          ? "此版本的 Claude Code 无法通过 SDK 接收 MCP 配置，请更新本机 CLI"
          : params.resume ? "无法恢复当前工作区的 Claude Code 原会话，请检查本机记录和登录状态"
          : "Claude SDK 初始化失败，请检查本机 CLI、配置和登录状态")
      }
      break
    case "prompt": await prompt(id, params); break
    case "steer": {
      const t = turn
      if (!t?.sent || t.cancelled || t.uuid !== params.turn) return fail(id, "当前回合已结束，补充消息未发送")
      const uuid = randomUUID()
      input.write({ ...userInput(uuid, params), priority: "next" } satisfies SDKUserMessage)
      t.steers ??= new Set()
      t.steers.add(uuid)
      write({ id, result: {} })
      break
    }
    case "interrupt": {
      const t = turn
      if (!t) break
      t.cancelled = true
      if (t.sent) {
        const receipt = await session.interrupt()
        if (receipt?.still_queued.some(uuid => uuid === t.uuid || t.steers?.has(uuid))) process.exit(1)
      }
      break
    }
    case undefined: pending.get(id)?.(result ?? false); break
    default: fail(id, "未知 Claude SDK 请求")
  }
}

const lines = createInterface({ input: process.stdin, crlfDelay: Infinity })
lines.on("line", line => { void dispatch(line).catch(() => process.exit(1)) })
lines.on("close", () => { session?.close(); process.exit(0) })
