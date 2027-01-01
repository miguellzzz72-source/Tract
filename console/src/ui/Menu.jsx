import { useEffect, useRef, useState } from 'react'
import { useRoute } from '../router.js'

// Menu is a button that opens a small panel under it. It closes when something in it is
// chosen, with Escape, and when the click or the focus goes elsewhere.
export function Menu({ label, className = '', button, children }) {
  const [open, setOpen] = useState(false)
  const box = useRef(null)
  const { screen, id, params } = useRoute()
  useEffect(() => setOpen(false), [screen, id, String(params)])
  useEffect(() => {
    if (!open) return undefined
    const away = (e) => { if (!box.current?.contains(e.target)) setOpen(false) }
    const key = (e) => {
      if (e.key !== 'Escape') return
      setOpen(false)
      box.current?.querySelector('button')?.focus()
    }
    window.addEventListener('pointerdown', away)
    window.addEventListener('focusin', away)
    window.addEventListener('keydown', key)
    return () => {
      window.removeEventListener('pointerdown', away)
      window.removeEventListener('focusin', away)
      window.removeEventListener('keydown', key)
    }
  }, [open])
  return (
    <div className="drop" ref={box}>
      <button type="button" className={className} aria-expanded={open} aria-label={label} onClick={() => setOpen(!open)}>{button}</button>
      {open && <div className="drop-panel">{children}</div>}
    </div>
  )
}
