import { Check, Copy } from 'lucide-react'
import { useEffect, useState } from 'react'

type Props = {
  text: string
  label?: string
  className?: string
}

/** Copies `text` to the clipboard and briefly confirms it. Callers set size and colour. */
export function CopyButton({ text, label = 'Copy', className = '' }: Props) {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle')

  useEffect(() => {
    if (state === 'idle') return
    const t = setTimeout(() => setState('idle'), 1600)
    return () => clearTimeout(t)
  }, [state])

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text)
      setState('copied')
    } catch {
      // Clipboard is unavailable on plain-http origins other than localhost.
      setState('failed')
    }
  }

  return (
    <button
      type="button"
      onClick={copy}
      className={`inline-flex cursor-pointer items-center justify-center gap-2 ${className}`}
    >
      {state === 'copied' ? (
        <Check aria-hidden="true" className="size-4" />
      ) : (
        <Copy aria-hidden="true" className="size-4" />
      )}
      {/* Every label sits in the same grid cell, so the button is always as wide as the
          longest one and does not resize (or push its neighbours) when the text changes. */}
      <span className="grid">
        {(['idle', 'copied', 'failed'] as const).map((s) => (
          <span
            key={s}
            aria-live={s === state ? 'polite' : undefined}
            aria-hidden={s === state ? undefined : true}
            className={`[grid-area:1/1] ${s === state ? '' : 'invisible'}`}
          >
            {s === 'copied' ? 'Copied' : s === 'failed' ? 'Copy failed' : label}
          </span>
        ))}
      </span>
    </button>
  )
}
