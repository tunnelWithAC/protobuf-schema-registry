import { Link } from 'react-router'

export type Crumb = { label: string; to?: string; mono?: boolean }

/** A breadcrumb trail; the last crumb is the current page. */
export function Breadcrumbs({ items }: { items: Crumb[] }) {
  return (
    <nav aria-label="Breadcrumb">
      <ol className="m-0 flex list-none flex-wrap items-center gap-2 p-0 text-sm text-muted">
        {items.map((c, i) => {
          const last = i === items.length - 1
          const font = c.mono ? 'font-mono text-[13px]' : ''
          return (
            <li key={i} className="flex items-center gap-2">
              {i > 0 && <span aria-hidden="true">/</span>}
              {last || !c.to ? (
                <span aria-current={last ? 'page' : undefined} className={`${font} text-ink`}>
                  {c.label}
                </span>
              ) : (
                <Link to={c.to} className={`${font} no-underline`}>
                  {c.label}
                </Link>
              )}
            </li>
          )
        })}
      </ol>
    </nav>
  )
}
