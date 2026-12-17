import type { ReactNode } from 'react'

export function PageHeading({ title, children }: { title: ReactNode; children?: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <h1 className="m-0 font-display text-4xl leading-tight font-semibold tracking-tight">
        {title}
      </h1>
      {children && <p className="m-0 text-muted">{children}</p>}
    </div>
  )
}
