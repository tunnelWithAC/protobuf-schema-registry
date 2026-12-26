import { ChevronDown } from 'lucide-react'
import type { SelectHTMLAttributes } from 'react'

/**
 * A native <select> with its own chevron. The browser's arrow ignores padding and sits
 * hard against the border, so we hide it and draw one inset from the right edge.
 */
export function Select({ className = '', ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <span className="relative inline-flex">
      <select {...props} className={`w-full cursor-pointer appearance-none pr-10 ${className}`} />
      <ChevronDown
        aria-hidden="true"
        className="pointer-events-none absolute top-1/2 right-3 size-4 -translate-y-1/2 text-muted"
      />
    </span>
  )
}
