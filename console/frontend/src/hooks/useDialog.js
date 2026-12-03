import { useState, useCallback } from 'react'

// The in-app question (docs/V4-GUI-AUDIT.md 4.3): a promise, so a call site
// reads like window.confirm, but nothing native is involved. ask() resolves
// true when the person confirms and false when they cancel or close it.
// Opts: {title, message, confirmLabel, danger}. One question at a time: a
// second ask while one is open answers the first with false.
export default function useDialog() {
  const [dialog, setDialog] = useState(null)
  const ask = useCallback((opts) => new Promise((resolve) => {
    setDialog(prev => {
      if (prev && prev.resolve) prev.resolve(false)
      return { ...opts, resolve }
    })
  }), [])
  const answer = useCallback((yes) => {
    setDialog(d => { if (d && d.resolve) d.resolve(!!yes); return null })
  }, [])
  return { dialog, ask, answer }
}
