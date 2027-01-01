import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { find } from '../search.js'
import { go } from '../router.js'
import { Icon } from './Icon.jsx'

// Palette finds a screen, a source or something to do, by typing part of its name.
export function Palette({ items, onClose }) {
  const id = useId()
  const box = useRef(null)
  const [text, setText] = useState('')
  const [at, setAt] = useState(0)
  const found = useMemo(() => find(items, text), [items, text])

  useEffect(() => {
    const dialog = box.current
    dialog.showModal()
    return () => dialog.close()
  }, [])
  useEffect(() => {
    document.getElementById(`${id}-${at}`)?.scrollIntoView({ block: 'nearest' })
  }, [at, id])

  function open(item) {
    onClose()
    go(...item.to)
  }

  function onKeyDown(e) {
    const move = { ArrowDown: 1, ArrowUp: -1 }[e.key]
    if (move && found.length) {
      e.preventDefault()
      setAt((at + move + found.length) % found.length)
    } else if (e.key === 'Enter' && found[at]) {
      e.preventDefault()
      open(found[at])
    }
  }

  return (
    <dialog ref={box} className="palette" aria-label="Buscar ou criar" onClose={onClose} onClick={(e) => e.target === box.current && onClose()}>
      <div>
        <input
          type="text" role="combobox" aria-expanded="true" aria-controls={`${id}-list`} aria-label="Buscar ou criar" autoFocus
          aria-activedescendant={found[at] ? `${id}-${at}` : undefined} autoComplete="off" spellCheck={false}
          placeholder="O que você procura?" value={text} onKeyDown={onKeyDown} onChange={(e) => { setText(e.target.value); setAt(0) }}
        />
        <ul id={`${id}-list`} role="listbox" aria-label="Resultados">
          {found.map((item, i) => (
            <li key={`${item.group}${item.name}`} id={`${id}-${i}`} role="option" aria-selected={i === at} onPointerMove={() => i !== at && setAt(i)} onClick={() => open(item)}>
              <Icon name={item.icon || item.to[0]} /><span>{item.name}</span><small>{item.group}</small>
            </li>
          ))}
        </ul>
        {found.length === 0 && <p role="status">Nada com esse nome. Tente “extrato” ou “chave”.</p>}
      </div>
    </dialog>
  )
}
