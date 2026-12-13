import { useInfiniteQuery, useMutation, useQuery } from '@tanstack/react-query'
import { useCallback, useState } from 'react'
import { api, problemMessage } from '../../api/client'
import { genres } from '../../facts'
import { plural } from '../../format'
import type { Entry } from '../../library'
import { useNear } from '../../near'
import styles from '../Library.module.css'
import lists from '../Lists.module.css'
import { Counter, FaceOut, Spine } from './Case'
import { loaded, n, type Query, type Shelf, useArrowKeys, useOnlyOpen } from './shared'

export const signs: Record<Shelf['shelf'], { name: string; note?: string }> = {
  new: { name: 'New in', note: 'Added in the last month' },
  rewind: { name: 'Be kind, rewind', note: 'Stopped partway' },
  watchlist: { name: 'On your watchlist', note: 'Already on your shelf' },
  new_season: { name: 'New season out', note: 'A season newer than yours has aired' },
  unfinished: { name: 'Unfinished box sets', note: 'Started, with episodes you own still to watch' },
  picks: { name: 'Staff picks', note: 'Rated 4½ stars or more' },
  rewatch: { name: 'Due a rewatch', note: 'Rated 4 stars or more and not watched for a year' },
  unwatched: { name: 'Unwatched corner' },
  nobody: { name: 'Nobody’s watched it', note: 'Not played by anyone in the house' },
  twice: { name: 'Owned twice', note: 'More than one copy of the same thing' },
  lent: { name: 'Lent out' },
  genre: { name: '' },
}

export const letters = '#ABCDEFGHIJKLMNOPQRSTUVWXYZ'.split('')

export const signName = (s: Shelf) =>
  s.shelf === 'genre' ? (genres([s.genre ?? '']) ?? s.genre ?? '') : signs[s.shelf].name

export function Shop({ profileID, onMore }: { profileID: number; onMore: (label: string, query: Query) => void }) {
  const [open, setOpen] = useState<{ shelf: string; entry: Entry; clerk?: boolean } | null>(null)
  const shelves = useQuery({
    queryKey: ['library', profileID, 'shelves'],
    queryFn: () => loaded(api.GET('/v1/library/shelves', { params: { query: { profile_id: profileID, size: 48 } } })),
  })
  const pick = useMutation({
    mutationFn: async () => {
      const { data, error, response } = await api.GET('/v1/library/pick', {
        params: { query: { profile_id: profileID } },
      })
      if (error) throw error
      return response.status === 204 ? null : (data ?? null)
    },
    onSuccess: (entry) => entry && setOpen({ shelf: 'unwatched', entry, clerk: true }),
  })
  const move = useCallback(
    (step: number) =>
      setOpen((cur) => {
        if (!cur) return cur
        const items = shelves.data?.find((s) => shelfKey(s) === cur.shelf)?.page.items ?? []
        const at = items.findIndex((x) => x.item.title.ids.tethr === cur.entry.item.title.ids.tethr)
        const next = at < 0 ? undefined : items[at + step]
        return next ? { shelf: cur.shelf, entry: next } : cur
      }),
    [shelves.data],
  )
  useArrowKeys(!!open, move)
  const close = useCallback(() => setOpen(null), [])
  useOnlyOpen(!!open, close)
  const toggle = (shelf: string, entry: Entry) =>
    setOpen(
      open?.shelf === shelf && open.entry.item.title.ids.tethr === entry.item.title.ids.tethr ? null : { shelf, entry },
    )

  return (
    <>
      {shelves.data?.map((s) => {
        const key = shelfKey(s)
        const label = signName(s)
        const query: Query = s.shelf === 'genre' ? { genre: s.genre } : { shelf: s.shelf }
        if (s.shelf === 'new' || s.shelf === 'rewind') {
          return (
            <section key={key} className={styles.aisle}>
              <div className={styles.sign}>
                <span className={styles.plate}>{label}</span>
                <span className={lists.faint}>
                  {signs[s.shelf].note} · {n(s.page.total)}
                </span>
                {s.page.total > 24 && (
                  <button
                    type="button"
                    className={`${lists.textButton} ${styles.signAction}`}
                    onClick={() => onMore(label, query)}
                  >
                    See all {n(s.page.total)}
                  </button>
                )}
              </div>
              <div className={styles.rack}>
                {s.page.items.slice(0, 24).map((e) => (
                  <FaceOut
                    key={e.item.title.ids.tethr}
                    entry={e}
                    picked={open?.shelf === key && open.entry.item.title.ids.tethr === e.item.title.ids.tethr}
                    onPick={() => toggle(key, e)}
                  />
                ))}
              </div>
              {open?.shelf === key && (
                <Counter key={open.entry.item.title.ids.tethr} entry={open.entry} profileID={profileID} />
              )}
            </section>
          )
        }
        return (
          <section key={key} className={styles.aisle}>
            <div className={styles.sign}>
              <span className={styles.plate}>{label}</span>
              <span className={lists.faint}>{fact(s)}</span>
              {s.shelf === 'unwatched' && (
                <button
                  type="button"
                  className={`${lists.textButton} ${styles.signAction}`}
                  onClick={() => pick.mutate()}
                  disabled={pick.isPending}
                >
                  Pick one for me
                </button>
              )}
            </div>
            <div className={styles.shelf}>
              {s.page.items.map((e) => (
                <Spine
                  key={e.item.title.ids.tethr}
                  entry={e}
                  picked={open?.shelf === key && open.entry.item.title.ids.tethr === e.item.title.ids.tethr}
                  onPick={() => toggle(key, e)}
                />
              ))}
              {s.page.total > s.page.items.length && (
                <button type="button" className={styles.more} onClick={() => onMore(label, query)}>
                  <span>and {n(s.page.total - s.page.items.length)} more</span>
                </button>
              )}
            </div>
            <div className={styles.edge} />
            {open?.shelf === key && (
              <Counter
                key={open.entry.item.title.ids.tethr}
                entry={open.entry}
                profileID={profileID}
                clerk={open.clerk}
                onAgain={() => pick.mutate()}
              />
            )}
            {s.shelf === 'unwatched' && pick.data === null && (
              <p className={lists.quiet}>There’s nothing here you haven’t started.</p>
            )}
            {s.shelf === 'unwatched' && pick.isError && <p className={lists.error}>{problemMessage(pick.error)}</p>}
          </section>
        )
      })}
      {shelves.isError && <p className={lists.error}>{problemMessage(shelves.error)}</p>}
      {shelves.data && <AToZ profileID={profileID} />}
    </>
  )
}

export function fact(s: Shelf) {
  const p = s.page
  if (s.shelf === 'unwatched') {
    const hours = Math.round(p.unwatched_minutes / 60)
    return `${plural(p.total, 'thing')}${hours ? `, ${plural(hours, 'hour')} unwatched` : ''}`
  }
  if (s.shelf === 'lent') return `${n(p.total)} lent out`
  if (s.shelf !== 'genre') return signs[s.shelf].note ?? `${n(p.total)} on the shelf`
  return [
    `${n(p.total)} on the shelf`,
    p.uhd && `${n(p.uhd)} in 4K`,
    p.tape && `${n(p.tape)} still on tape`,
    p.lent && `${n(p.lent)} lent out`,
  ]
    .filter(Boolean)
    .join(', ')
}

export const shelfKey = (s: Shelf) => (s.shelf === 'genre' ? `genre-${s.genre}` : s.shelf)

export function AToZ({ profileID }: { profileID: number }) {
  return (
    <section className={styles.aisle}>
      <div className={styles.sign}>
        <span className={styles.plate}>A to Z</span>
        <span className={lists.faint}>Everything, in order</span>
      </div>
      <nav className={styles.jump} aria-label="Jump to a letter">
        {letters.map((l) => (
          <a key={l} className={styles.letter} href={`#letter-${l === '#' ? 'other' : l}`}>
            {l}
          </a>
        ))}
      </nav>
      {letters.map((l) => (
        <LetterShelf key={l} letter={l} profileID={profileID} />
      ))}
    </section>
  )
}

export function LetterShelf({ letter, profileID }: { letter: string; profileID: number }) {
  const [ref, near] = useNear<HTMLDivElement>()
  const [open, setOpen] = useState<Entry | null>(null)
  const pages = useInfiniteQuery({
    queryKey: ['library', profileID, 'letter', letter],
    enabled: near,
    initialPageParam: 1,
    queryFn: ({ pageParam }) =>
      loaded(
        api.GET('/v1/library', {
          params: { query: { profile_id: profileID, letter, sort: 'title', limit: 60, page: pageParam } },
        }),
      ),
    getNextPageParam: (last) => (last.page * last.limit < last.total ? last.page + 1 : undefined),
  })
  const items = pages.data?.pages.flatMap((p) => p.items) ?? []
  const total = pages.data?.pages[0]?.total
  const id = `letter-${letter === '#' ? 'other' : letter}`
  const move = useCallback(
    (step: number) =>
      setOpen((cur) => {
        const at = items.findIndex((x) => x.item.title.ids.tethr === cur?.item.title.ids.tethr)
        return (at < 0 ? undefined : items[at + step]) ?? cur
      }),
    [items],
  )
  useArrowKeys(!!open, move)
  const close = useCallback(() => setOpen(null), [])
  useOnlyOpen(!!open, close)
  if (total === 0) return <div id={id} />
  return (
    <div ref={ref} id={id}>
      <div className={styles.run}>
        <span className={styles.runLetter}>{letter}</span>
        {total !== undefined && <span className={`${lists.code} ${lists.faint}`}>{n(total)}</span>}
      </div>
      <div
        className={styles.shelf}
        onScroll={(ev) => {
          const s = ev.currentTarget
          if (s.scrollLeft + s.clientWidth > s.scrollWidth - 400 && pages.hasNextPage && !pages.isFetchingNextPage)
            pages.fetchNextPage()
        }}
        style={{ minHeight: 266 }}
      >
        {items.map((e) => (
          <Spine
            key={e.item.title.ids.tethr}
            entry={e}
            picked={open?.item.title.ids.tethr === e.item.title.ids.tethr}
            onPick={() => setOpen(open?.item.title.ids.tethr === e.item.title.ids.tethr ? null : e)}
          />
        ))}
      </div>
      <div className={styles.edge} />
      {pages.isError && <p className={lists.error}>{problemMessage(pages.error)}</p>}
      {open && <Counter key={open.item.title.ids.tethr} entry={open} profileID={profileID} />}
    </div>
  )
}
