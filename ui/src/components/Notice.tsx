import type { ReactNode } from 'react'

/** A centred card for loading, empty and error states. */
export function Notice({ children, role }: { children: ReactNode; role?: 'status' | 'alert' }) {
  return (
    <section
      role={role}
      className="flex flex-col items-center gap-1 rounded-xl border border-line bg-surface px-5 py-10 text-center"
    >
      {children}
    </section>
  )
}
