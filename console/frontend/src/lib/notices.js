// The console's notices (docs/V4-GUI-AUDIT.md 4.3), as a pure reducer so the
// rules are testable without a window. Three kinds, and NO TIMER on any:
//   progress  something is under way; replaced by what happens next
//   result    it finished (ok, info or warning tone); stays until the next
//             action or until dismissed
//   error     it failed; stays until dismissed (a new progress or result does
//             not hide it: the person must have seen it)
export const initialNotice = null

export function noticeReducer(state, action) {
  switch (action.type) {
    case 'progress':
      return state && state.kind === 'error' ? state : { kind: 'progress', tone: 'info', message: action.message }
    case 'result':
      return state && state.kind === 'error' ? state : { kind: 'result', tone: action.tone || 'ok', message: action.message }
    case 'error':
      return { kind: 'error', tone: 'error', message: action.message }
    case 'dismiss':
      return null
    default:
      return state
  }
}

// The symbol a notice carries (lib/symbols.js); progress shows "running".
export const noticeSymbol = (n) => (!n ? null
  : n.kind === 'progress' ? 'running'
    : n.tone === 'error' ? 'failure' : n.tone === 'warn' ? 'warning' : n.tone === 'ok' ? 'success' : null)
