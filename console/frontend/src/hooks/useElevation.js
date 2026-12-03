import { useState, useEffect, useCallback } from 'react'
import { GetCaller, GetStartTab, Elevate, EndElevated } from '../lib/bindings'

// Who this window is to the service (docs/V4-LOCAL-API.md section 6): whether
// its token is elevated, and which tab it was started for when it is the
// elevated window itself. Read once; the service judges every request by the
// token, so nothing here is a permission, only what to draw.
//
//   known       the service has said; until then nothing about elevation shows
//   elevated    this window's token is an elevated administrator's
//   startTab    non-empty only in the elevated window
//   elevate(tab)  start the elevated window and return the tab to come back to
//   leave(tab)    (elevated window) end the session on that tab
export default function useElevation(serviceUp) {
  const [state, setState] = useState({ known: false, elevated: false, startTab: '' })
  useEffect(() => {
    if (!serviceUp || !GetCaller) return
    let live = true
    ;(async () => {
      try {
        const [who, startTab] = await Promise.all([GetCaller(), GetStartTab ? GetStartTab() : '']).then(([a, b]) => [a, b || ''])
        if (live) setState({ known: true, elevated: !!who.elevated, startTab })
      } catch { /* unknown stays unknown: no button is drawn */ }
    })()
    return () => { live = false }
  }, [serviceUp])
  const elevate = useCallback((tab) => Elevate(tab), [])
  const leave = useCallback((tab) => { if (EndElevated) EndElevated(tab) }, [])
  return { ...state, elevate, leave }
}
