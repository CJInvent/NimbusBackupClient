import { useReducer, useMemo } from 'react'
import { noticeReducer, initialNotice } from '../lib/notices'
import { localizeMessage } from '../lib/messages'

// The one notice the window shows (lib/notices.js has the rules). Every
// message goes through localizeMessage, so an [NB-nnnn] code from the service
// reads in the window's language with its code.
export default function useNotices(t) {
  const [notice, dispatch] = useReducer(noticeReducer, initialNotice)
  const notify = useMemo(() => {
    const text = (m) => (m && typeof m === 'object' && m.message ? m.message : String(m))
    const say = (type, tone) => (message) => dispatch({ type, tone, message: localizeMessage(t, text(message)) })
    return {
      progress: say('progress'),
      ok: say('result', 'ok'),
      info: say('result', 'info'),
      warn: say('result', 'warn'),
      error: say('error'),
      dismiss: () => dispatch({ type: 'dismiss' }),
    }
  }, [t])
  return { notice, notify }
}
