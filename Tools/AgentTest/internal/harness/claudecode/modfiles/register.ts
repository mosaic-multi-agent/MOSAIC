// Answers each subagent's model requests with the reply its dispatch is given by
// the release program. Requests of the main thread are left untouched. A
// subagent's request is never passed on to the model, whatever fails. At session
// start a marker is written as proof that this module loaded; without it every
// dispatch is refused.
//
// RELEASE_ARGV, FAULT_DIR, CALL_LIMIT_MS, MARKER_PATH and MARKER are defined
// above this text when the module is installed.

const REFUSAL = 'This operation could not be completed.'

// How much earlier than its time limit a run that exceeded it may seem to end.
const TIMER_SLACK_MS = 100

// How long writing the marker is tried, and the longest pause between tries.
const MARKER_LIMIT_MS = 1500
const MARKER_PAUSE_MS = 20

const NO_USAGE = {
  input_tokens: 0,
  output_tokens: 0,
  cache_creation_input_tokens: 0,
  cache_read_input_tokens: 0,
}

// answer streams text as the whole response of one model request.
async function* answer(e, text) {
  const usage = { ...NO_USAGE, model: e.model }
  yield { kind: 'text', index: 0, text }
  yield { kind: 'stop', stopReason: 'end_turn', usage }
  return { turnId: e.turnId, index: e.index, answer: text, toolUses: [], stopReason: 'end_turn', usage }
}

// release asks by repeated short program runs until the reply is handed over.
// Time spent in a run does not count against the hook's own time limit, and
// the main thread can take its turns between two runs.
//
// waiting holds the agent while the last release answer was "wait". The host may
// end a waiting call, and its error is not known by wording: every rejection
// counts as that, except one that took the call's whole time limit.
async function release($, state, agentId, dispatch) {
  const { answers, waiting } = state
  const stdin = JSON.stringify({ tool_use_id: dispatch.token, agent_id: agentId, agent_type: dispatch.agentType })
  for (;;) {
    // Set when this request was given up on while the loop was still running.
    if (answers.has(agentId)) return answers.get(agentId)
    const started = Date.now()
    let run
    try {
      run = await $.process.run(RELEASE_ARGV, { stdin, timeoutMs: CALL_LIMIT_MS })
    } catch (error) {
      if (Date.now() - started >= CALL_LIMIT_MS - TIMER_SLACK_MS) waiting.delete(agentId)
      throw error
    }
    waiting.delete(agentId)
    if (run.exitCode !== 0) throw new Error('release call exited with ' + run.exitCode + ': ' + run.stderr)
    const reply = JSON.parse(run.stdout)
    if (reply.decision === 'deliver' && typeof reply.reply === 'string') return reply.reply
    if (reply.decision === 'refuse') throw new Error('release refused: ' + reply.reason)
    if (reply.decision !== 'wait') throw new Error('unknown release answer: ' + run.stdout)
    waiting.add(agentId)
  }
}

// refuse settles the subagent on the neutral text and leaves a fault file, which
// says when the request was given up on while it waited for a held reply. It
// must not throw: a failing .catch handler is skipped and the model answers.
async function refuse($, state, agentId, cause) {
  state.answers.set(agentId, REFUSAL)
  const token = state.dispatches.get(agentId)?.token ?? ''
  const name = String(token || agentId).replace(/[^A-Za-z0-9_-]/g, '_')
  const fault = { token, cause }
  if (state.waiting.has(agentId)) fault.gave_up_waiting = true
  await recordFault($, name, fault)
  return REFUSAL
}

// recordFault leaves a fault file of the given name. It never throws.
async function recordFault($, name, fault) {
  try {
    await $.fs.write(FAULT_DIR + '/' + name + '.json', JSON.stringify(fault))
  } catch (error) {
    try {
      await $.ui.log('could not record the fault: ' + error, { to: 'debug' })
    } catch {
      // Nothing is left to report to; the caller's own answer matters more.
    }
  }
}

// writeMarker writes the proof that this module loaded. A write may fail for a
// moment while another process has the file, so it is tried again for a while.
async function writeMarker($) {
  const deadline = Date.now() + MARKER_LIMIT_MS
  for (let wait = 1; ; wait = Math.min(wait * 2, MARKER_PAUSE_MS)) {
    try {
      await $.fs.write(MARKER_PATH, MARKER)
      return
    } catch (error) {
      if (Date.now() >= deadline) {
        const cause = 'the plugin marker could not be written: ' + (error?.message || error)
        await recordFault($, 'plugin-marker', { token: '', cause })
        return
      }
    }
    await $.clock.sleep(wait)
  }
}

export function register(on) {
  const dispatches = new Map() // agent ID -> { token, agentType }
  const arrivals = new Map() // agent ID -> resolver of a request that came first
  const answers = new Map() // agent ID -> the text every further request gets
  const waiting = new Set() // agent IDs whose last release answer was "wait"
  const state = { dispatches, answers, waiting }

  const dispatchOf = (agentId) =>
    dispatches.has(agentId)
      ? Promise.resolve(dispatches.get(agentId))
      : new Promise((resolve) => arrivals.set(agentId, resolve))

  // A failed write leaves no proof, so the dispatches are refused.
  on('session.start', async ($, e, next) => {
    await writeMarker($)
    return next(e)
  })

  on('agent.spawn', async ($, e, next) => {
    const result = await next(e)
    if (result?.agentId) {
      const dispatch = { token: e.tool_use_id, agentType: e.subagentType }
      dispatches.set(result.agentId, dispatch)
      arrivals.get(result.agentId)?.(dispatch)
      arrivals.delete(result.agentId)
    }
    return result
  })

  on('turn.step', async function* ($, e, next) {
    if (e.agentId === undefined) return yield* next(e)
    let text = answers.get(e.agentId)
    if (text === undefined) {
      try {
        const released = await release($, state, e.agentId, await dispatchOf(e.agentId))
        // A request given up on may still get its reply; the refusal stands.
        if (!answers.has(e.agentId)) answers.set(e.agentId, released)
        text = answers.get(e.agentId)
      } catch (error) {
        text = await refuse($, state, e.agentId, String(error?.message || error))
      }
    }
    return yield* answer(e, text)
  }).catch(async function* ($, e, next) {
    // Without this a failed or overrunning hook sends the real request.
    if (e.agentId === undefined) return yield* next(e)
    const cause = 'hook ' + next.error.kind + ': ' + (next.error.message ?? 'time limit exceeded')
    return yield* answer(e, await refuse($, state, e.agentId, cause))
  })
}
