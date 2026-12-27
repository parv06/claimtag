// claimtag's second line in Claude Code.
//
// The hooks in hooks.json are asked about prompts, tool calls and what comes
// back from them. About some of what Claude Code sends to a model no hook is
// asked: the name that /rename makes, /btw, /subtask, a recap. This module is
// shown every request that Claude Code itself sends, just before it leaves, and
// takes the secrets out of it by the rules of claimtag's gate.
//
// It judges nothing itself. The body of a request goes to the program claimtag
// on this computer and nowhere else. The headers, with the key or the login in
// them, stay where they are: they are neither read nor passed on.

// "claimtag agents install" puts the full path of the program here.
const PROGRAM = "claimtag"

// How long the program may take for one request, in milliseconds.
const LIMIT = 30_000

// How the addresses end at which a model answers: Anthropic's own and those made
// like it, Amazon Bedrock, Google Cloud.
const ASKS_A_MODEL = /(\/messages(\/count_tokens)?|\/invoke(-with-response-stream)?|:(rawPredict|streamRawPredict))$/

// The addresses of claimtag's gate, when Claude Code was started behind it. What
// goes there is looked at there.
let gates = []

// What the person was told last. It is said once, and not at every request.
let said = ""

async function look($, e, next) {
  const { plugin, tier } = next.origin ?? {}
  const address = e.url.split(/[?#]/, 1)[0]
  if (plugin !== "engine" || tier !== "core" || !ASKS_A_MODEL.test(address)) return next(e)
  if (gates.some((gate) => address.startsWith(gate + "/"))) return next(e)
  const body = e.init?.body
  if (body === undefined || body === "") return next(e)
  if (typeof body !== "string") return refuse("it is no text, so it could not be checked.")

  let ran
  try {
    ran = await $.process.run([PROGRAM, "filter", "--request", "--agent", "claude-code"], { stdin: body, timeoutMs: LIMIT })
  } catch {
    return refuse(`the program ${PROGRAM} could not be started, or took longer than ${LIMIT / 1000} seconds. Without it nothing is checked, so nothing is sent.`)
  }
  if (/not defined: -request$/m.test(ran.stderr)) {
    // A program from before this module, as after an update of the plugin alone.
    // The hooks do with it what they did, and to stop every request would help
    // nobody.
    tell($, "claimtag: the program claimtag is older than its module for Claude Code and cannot look at requests. The hooks work as before. Update claimtag to have requests looked at, too.")
    return next(e)
  }
  if (ran.exitCode !== 0) {
    // What the program says holds nothing of the request.
    const why = /^claimtag: (.*)$/m.exec(ran.stderr)?.[1]
    return why ? { deny: "claimtag " + why } : refuse("the program claimtag failed. To see why, run: claimtag doctor")
  }
  const answer = ran.isStdoutTruncated ? undefined : read(ran.stdout)
  const clean = changed(body, answer)
  if (clean === undefined) return refuse("what the program claimtag answered about it makes no sense. Is the program as new as its plugin? To see more, run: claimtag doctor")

  if (Array.isArray(answer.gates)) gates = answer.gates.filter((gate) => typeof gate === "string" && gate !== "")
  tell($, typeof answer.warn === "string" ? answer.warn : "")
  return next(clean === body ? e : { ...e, init: { ...e.init, body: clean } })
}

function tell($, text) {
  if (text === said) return
  said = text
  if (text) $.ui.log(text)
}

function refuse(why) {
  return { deny: "claimtag stopped this request before it went to the model: " + why }
}

function read(text) {
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

// changed makes the changes that the program named. There is no result when they
// cannot be meant for this body.
function changed(body, answer) {
  if (answer?.length !== body.length || !Array.isArray(answer.edits)) return undefined
  let clean = ""
  let at = 0
  for (const edit of answer.edits) {
    const { start, end, text } = edit ?? {}
    if (![start, end].every(Number.isInteger) || start < at || end < start || end > body.length || typeof text !== "string") return undefined
    clean += body.slice(at, start) + text
    at = end
  }
  return clean + body.slice(at)
}

export function register(on) {
  on("http.fetch", look).catch(async ($, e, next) => {
    // The request was looked at and sent, and what failed is its way to the
    // service: that stands. The event here is the one from before the look, so
    // its body goes no further.
    if (next.called) return next({ ...e, init: { ...e.init, body: undefined } })
    return refuse(`the look at it failed (${next.error?.kind}).`)
  })
}
