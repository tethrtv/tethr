import { keepPreviousData, useInfiniteQuery } from '@tanstack/react-query'
import { type ReactNode, useEffect, useRef, useState } from 'react'
import { api, problemMessage } from '../../api/client'
import { Button } from '../../components/Button'
import { Cover } from '../../components/Cover'
import { Slip, SlipBody, SlipFoot } from '../../components/Slip'
import { Rated } from '../../components/Stars'
import { TitleLink } from '../../components/TitleLink'
import { genres } from '../../facts'
import { ago, duration, plural } from '../../format'
import { type Entry, formatName, mainCopy, played, seasonsLine, stickers } from '../../library'
import { useNear } from '../../near'
import { useDetails } from '../../tmdb'
import styles from '../Library.module.css'
import lists from '../Lists.module.css'
import { loaded, n, type Query } from './shared'

export type Column = 'copy' | 'quality' | 'year' | 'genre' | 'runtime' | 'rating' | 'played' | 'lent' | 'added'

export type Sort = NonNullable<Query['sort']>

export const columns: { key: Column; label: string; sort?: Sort; on: boolean }[] = [
  { key: 'copy', label: 'Copy', on: true },
  { key: 'quality', label: 'Quality', on: true },
  { key: 'year', label: 'Year', sort: 'year', on: false },
  { key: 'genre', label: 'Genre', on: false },
  { key: 'runtime', label: 'Runtime', sort: 'runtime', on: false },
  { key: 'rating', label: 'Your rating', sort: 'rating', on: false },
  { key: 'played', label: 'Played', sort: 'plays', on: true },
  { key: 'lent', label: 'Lent to', on: false },
  { key: 'added', label: 'Added', sort: 'added', on: true },
]

export function storedColumns(): Column[] {
  try {
    const saved = JSON.parse(localStorage.getItem('tethr.library.columns') ?? 'null')
    if (Array.isArray(saved)) return columns.filter((c) => saved.includes(c.key)).map((c) => c.key)
  } catch {}
  return columns.filter((c) => c.on).map((c) => c.key)
}

export function ListView({ query }: { query: Query }) {
  const [shown, setShown] = useState<Column[]>(storedColumns)
  const [picking, setPicking] = useState(false)
  const [order, setOrder] = useState<{ sort: Sort; order: 'asc' | 'desc' } | null>(null)
  const sorted: Query = order ? { ...query, sort: order.sort, order: order.order } : query
  const pages = useInfiniteQuery({
    queryKey: ['library', query.profile_id, 'list', sorted],
    initialPageParam: 1,
    placeholderData: keepPreviousData,
    queryFn: ({ pageParam }) =>
      loaded(api.GET('/v1/library', { params: { query: { ...sorted, limit: 100, page: pageParam } } })),
    getNextPageParam: (last) => (last.page * last.limit < last.total ? last.page + 1 : undefined),
  })
  const end = useRef<HTMLParagraphElement>(null)
  const { hasNextPage, isFetchingNextPage, isError, fetchNextPage } = pages
  useEffect(() => {
    const el = end.current
    if (!el || !hasNextPage || isFetchingNextPage || isError) return
    const o = new IntersectionObserver(
      ([e]) => {
        if (e.isIntersecting) fetchNextPage()
      },
      { rootMargin: '400px 0px' },
    )
    o.observe(el)
    return () => o.disconnect()
  }, [hasNextPage, isFetchingNextPage, isError, fetchNextPage])
  const items = pages.data?.pages.flatMap((p) => p.items) ?? []
  const total = pages.data?.pages[0]?.total ?? 0
  const start: Sort = query.sort ?? (query.shelf === 'picks' ? 'rating' : 'added')
  const current = order ?? { sort: start, order: start === 'title' ? 'asc' : 'desc' }
  const sortBy = (sort: Sort) =>
    setOrder(
      current.sort === sort
        ? { sort, order: current.order === 'asc' ? 'desc' : 'asc' }
        : { sort, order: sort === 'title' ? 'asc' : 'desc' },
    )
  const save = (next: Column[]) => {
    setShown(next)
    const column = columns.find((c) => c.sort && c.sort === order?.sort)
    if (column && !next.includes(column.key)) setOrder(null)
    try {
      localStorage.setItem('tethr.library.columns', JSON.stringify(next))
    } catch {}
  }
  const visible = columns.filter((c) => shown.includes(c.key))
  const head = (label: string, sort?: Sort, className?: string) => {
    const on = sort && current.sort === sort
    return (
      <th
        key={label}
        className={className}
        aria-sort={on ? (current.order === 'asc' ? 'ascending' : 'descending') : undefined}
      >
        {sort ? (
          <button
            type="button"
            className={on ? `${styles.sortBy} ${styles.sorted}` : styles.sortBy}
            onClick={() => sortBy(sort)}
          >
            {label}
            {on && <span aria-hidden="true">{current.order === 'asc' ? ' ↑' : ' ↓'}</span>}
          </button>
        ) : (
          label
        )}
      </th>
    )
  }
  return (
    <>
      <p className={styles.listTools}>
        <button type="button" className={lists.textButton} onClick={() => setPicking(true)}>
          Columns
        </button>
      </p>
      <table className={styles.table}>
        <thead>
          <tr>
            {head('Title', 'title')}
            {visible.map((c) => head(c.label, c.sort, c.key === 'added' ? styles.colAdded : undefined))}
          </tr>
        </thead>
        <tbody>
          {items.map((e) => (
            <Row key={e.item.title.ids.tethr} entry={e} columns={visible.map((c) => c.key)} />
          ))}
        </tbody>
      </table>
      {pages.isError && <p className={lists.error}>{problemMessage(pages.error)}</p>}
      <p ref={end} className={lists.faint}>
        {pages.data &&
          (total === 0
            ? 'Nothing on your shelves matches that.'
            : items.length < total
              ? `Showing ${n(items.length)} of ${n(total)}. More load as you scroll.`
              : `All ${plural(total, 'title')} shown.`)}
      </p>
      <Slip open={picking} onClose={() => setPicking(false)} title="Columns">
        <SlipBody>
          <div className={styles.ticks}>
            {columns.map((c) => (
              <label key={c.key}>
                <input
                  type="checkbox"
                  checked={shown.includes(c.key)}
                  onChange={(ev) =>
                    save(
                      ev.target.checked
                        ? columns.filter((x) => x.key === c.key || shown.includes(x.key)).map((x) => x.key)
                        : shown.filter((k) => k !== c.key),
                    )
                  }
                />
                {c.label}
              </label>
            ))}
          </div>
        </SlipBody>
        <SlipFoot>
          <Button variant="plain" onClick={() => setPicking(false)}>
            Done
          </Button>
          <Button variant="text" onClick={() => save(columns.filter((c) => c.on).map((c) => c.key))}>
            Back to the usual
          </Button>
        </SlipFoot>
      </Slip>
    </>
  )
}

export function Row({ entry: e, columns: cols }: { entry: Entry; columns: Column[] }) {
  const [ref, near] = useNear<HTMLTableRowElement>()
  const meta = useDetails(e.item.type === 'movie' ? 'movie' : 'show', e.item.title.ids.tmdb, near)
  const main = mainCopy(e.copies)
  const name = e.item.title.name ?? meta?.name ?? 'Untitled'
  const physical = e.copies.filter((c) => c.media_type !== 'digital')
  const digital = e.copies.find((c) => c.media_type === 'digital')
  const lent = e.copies.find((c) => c.lent_to)
  const cell: Record<Column, ReactNode> = {
    copy: (
      <td key="copy">
        {[...new Set(physical.map((c) => formatName(c)))].join(', ')}
        {digital && <> {<span className={styles.dashed}>{formatName(digital)}</span>}</>}
        {lent && !cols.includes('lent') && (
          <small className={lists.faint} style={{ display: 'block' }}>
            Lent to {lent.lent_to}
          </small>
        )}
      </td>
    ),
    quality: (
      <td key="quality">
        <span className={styles.inlineStickers}>
          {stickers(main).map((s) =>
            s.loud ? (
              <span key={s.text} className={styles.sticker}>
                {s.text}
              </span>
            ) : (
              <span key={s.text} className={styles.quietSticker}>
                {s.text}
              </span>
            ),
          )}
        </span>
      </td>
    ),
    year: (
      <td key="year" className={`${styles.soft} ${lists.code}`}>
        {e.item.title.year}
      </td>
    ),
    genre: (
      <td key="genre" className={styles.soft}>
        {genres((e.genres ?? []).slice(0, 2))}
      </td>
    ),
    runtime: (
      <td key="runtime" className={styles.soft}>
        {e.item.title.runtime_minutes ? duration(e.item.title.runtime_minutes) : ''}
      </td>
    ),
    rating: <td key="rating">{e.rating ? <Rated rating={e.rating} small /> : null}</td>,
    played: (
      <td key="played" className={styles.soft}>
        {e.paused !== undefined ? played(e) : !e.plays ? 'Never' : e.plays === 1 ? 'Once' : `${e.plays} times`}
      </td>
    ),
    lent: (
      <td key="lent" className={styles.soft}>
        {lent?.lent_to}
      </td>
    ),
    added: (
      <td key="added" className={`${styles.soft} ${styles.colAdded}`}>
        {ago(e.added_at)}
      </td>
    ),
  }
  return (
    <tr ref={ref}>
      <td className={styles.colName}>
        <span className={styles.rowName}>
          <Cover id={e.item.title.ids.tethr ?? 0} name={name} poster={meta?.poster} size="xs" />
          <span>
            <TitleLink type={e.item.type} slug={e.item.title.slug} className={styles.rowLink}>
              {name}
            </TitleLink>
            <small>
              {[cols.includes('year') ? undefined : e.item.title.year, seasonsLine(e)].filter(Boolean).join(' · ')}
            </small>
          </span>
        </span>
      </td>
      {cols.map((c) => cell[c])}
    </tr>
  )
}
