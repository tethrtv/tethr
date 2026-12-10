import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { type CSSProperties, type ReactNode, useEffect, useState } from 'react'
import { api } from '../api/client'
import type { components } from '../api/schema'
import { Cover } from '../components/Cover'
import { ListCover } from '../components/ListCover'
import { useWatching } from '../components/Shell'
import { Rated } from '../components/Stars'
import { Television } from '../components/Television'
import { TitleLink } from '../components/TitleLink'
import { WaitingPlays } from '../components/WaitingPlays'
import { ago, dayLabel, ep, playedAgo, plural } from '../format'
import { image, useDetails, useTrending } from '../tmdb'
import { goesOutside, listParams, ownerName } from './MyLists'
import styles from './Today.module.css'
import { useSeen, useYear } from './Year'

type Title = components['schemas']['Title']
type Profile = components['schemas']['Me']['profiles'][number]

type Pick = { key: string; kind: 'movie' | 'show'; title: Title; detail: string }

const kindOf = (t: { type?: string }) => (t.type === 'movie' ? 'movie' : 'show')
const hourName = (h: number) => (h === 0 ? 'midnight' : h === 12 ? 'noon' : h < 12 ? `${h}am` : `${h - 12}pm`)

async function load<T>(request: Promise<{ data?: T; error?: unknown }>) {
  const { data, error } = await request
  if (error) throw error
  return data as T
}

function airsIn(day: string) {
  const now = new Date()
  return Math.round((Date.parse(day) - Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())) / 86400000)
}

function airsOn(days: number, day: string) {
  if (days === 0) return 'Tonight'
  if (days === 1) return 'Tomorrow'
  return new Date(`${day}T12:00:00Z`).toLocaleDateString('en-GB', { weekday: 'long' })
}

export function Today() {
  const { me, profile } = useWatching()
  const params = { query: { profile_id: profile.id } }
  const paused = useQuery({
    queryKey: ['playback', profile.id],
    queryFn: () => load(api.GET('/v1/playback', { params })),
  })
  const next = useQuery({
    queryKey: ['up-next', profile.id],
    queryFn: () => load(api.GET('/v1/up-next', { params })),
  })
  const lists = useQuery({
    queryKey: ['up-next-lists', profile.id],
    queryFn: () => load(api.GET('/v1/up-next/lists', { params })),
  })
  const upcoming = useQuery({
    queryKey: ['upcoming', profile.id],
    queryFn: () => load(api.GET('/v1/upcoming', { params })),
  })
  const recent = useQuery({
    queryKey: ['history', profile.id, 'today'],
    queryFn: () => load(api.GET('/v1/history', { params: { query: { profile_id: profile.id, limit: 200 } } })),
  })
  const now = new Date()
  const year = useYear(profile.id, now.getFullYear())

  const heading = `Today, ${now.toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long' })}`
  const loading = paused.isPending || next.isPending || recent.isPending
  const failed = paused.isError || next.isError || recent.isError
  const fresh = !loading && !failed && recent.data?.total === 0 && !paused.data?.length && !next.data?.length

  const picks: Pick[] = []
  const seen = new Set<number>()
  for (const p of paused.data ?? []) {
    const id = p.item.title.ids.tethr ?? 0
    if (seen.has(id)) continue
    seen.add(id)
    const where = p.item.episode ? `${ep(p.item.episode.season, p.item.episode.number)}, ` : ''
    picks.push({
      key: `paused-${p.id}`,
      kind: kindOf(p.item),
      title: p.item.title,
      detail: `${where}paused ${Math.round(p.progress)}% in`,
    })
  }
  for (const e of next.data ?? []) {
    if (picks.length >= 4) break
    const id = e.show.ids.tethr ?? 0
    if (seen.has(id)) continue
    seen.add(id)
    picks.push({
      key: `next-${id}`,
      kind: 'show',
      title: e.show,
      detail: `Next is ${ep(e.next.season, e.next.number)}`,
    })
  }

  const week = (upcoming.data ?? []).filter((u) => {
    const days = u.episode.first_aired ? airsIn(u.episode.first_aired) : -1
    return days >= 0 && days < 7
  })
  const others = me.profiles.filter((p) => p.id !== profile.id)
  const hours = year.data?.hours ?? []
  const peak = hours.some((n) => n > 0) ? hours.indexOf(Math.max(...hours)) : -1

  return (
    <div className={styles.page}>
      <title>Today · Tethr</title>
      <header className={styles.head}>
        <div className={styles.words}>
          <h1 className={styles.title}>{heading}</h1>
          {!loading && (
            <p className={styles.lead}>
              {failed ? (
                'Tethr couldn’t load everything for today. Try again in a moment.'
              ) : fresh ? (
                'Nothing on yet. Bring your history over or connect a player, and this page fills up with what to watch next.'
              ) : picks[0] ? (
                <Tonight pick={picks[0]} peak={peak} />
              ) : (
                'Nothing on the go. Start something in any connected app and it’ll show up here.'
              )}
            </p>
          )}
        </div>
        <Room pick={fresh ? undefined : picks[0]} />
      </header>

      <WaitingPlays />

      {fresh && <GetStarted />}

      {picks.length > 0 && (
        <Block title="Pick up where you left off" to="/up-next" more="All of Up next">
          {picks.slice(0, 4).map((p) => (
            <Row key={p.key} kind={p.kind} title={p.title} detail={p.detail} />
          ))}
        </Block>
      )}

      {week.length > 0 && (
        <Block title="On this week" to="/up-next" more="Everything coming up">
          {week.slice(0, 5).map((u) => {
            const day = u.episode.first_aired ?? ''
            return (
              <Row
                key={u.episode.ids.tethr}
                kind="show"
                title={u.show}
                detail={`${airsOn(airsIn(day), day)}, ${ep(u.episode.season, u.episode.number)}${u.watchlist ? ', from your watchlist' : ''}`}
              />
            )
          })}
        </Block>
      )}

      {!!lists.data?.length && (
        <Block title="From your lists" to="/lists" more="Your lists">
          {lists.data.slice(0, 4).map((l) => {
            const film = l.next.type === 'movie'
            const where = `${film ? 'Film' : 'Show'} ${l.position} of ${l.list.item_count ?? '?'} in ${l.list.name}`
            const episode = l.next.episode ? `, ${ep(l.next.episode.season, l.next.episode.number)}` : ''
            return (
              <Row key={l.list.id} kind={film ? 'movie' : 'show'} title={l.next.title} detail={`${where}${episode}`} />
            )
          })}
        </Block>
      )}

      <OnYourWatchlist profileID={profile.id} skip={new Set([...seen, ...week.map((u) => u.show.ids.tethr ?? 0)])} />

      {others.length > 0 && (
        <Block title="Household">
          {others.map((p) => (
            <Housemate key={p.id} profile={p} />
          ))}
        </Block>
      )}

      {goesOutside(profile.kind) && <PeopleYouFollow profileID={profile.id} />}

      {year.data && year.data.plays > 0 && recent.data && <Month y={year.data} recent={recent.data} />}

      <TopTen profileID={profile.id} />
      <Trending />
      <ListsPeopleFollow profileID={profile.id} />
    </div>
  )
}

function Tonight({ pick, peak }: { pick: Pick; peak: number }) {
  const meta = useDetails(pick.kind, pick.title.ids.tmdb)
  const name = meta?.name ?? pick.title.name ?? 'Untitled'
  return (
    <>
      {peak >= 0 ? `You usually press play around ${hourName(peak)}, and` : 'Next up is'} {peak >= 0 && 'next up is '}
      <strong>{name}</strong>
      {pick.detail.startsWith('Next is ') ? `, ${pick.detail.slice(8)}` : `, ${pick.detail}`}.
    </>
  )
}

function useEvening() {
  const [hour, setHour] = useState(() => new Date().getHours())
  useEffect(() => {
    const tick = setInterval(() => setHour(new Date().getHours()), 5 * 60 * 1000)
    return () => clearInterval(tick)
  }, [])
  return hour >= 17 || hour < 6
}

function Room({ pick }: { pick?: Pick }) {
  const meta = useDetails(pick?.kind ?? 'show', pick?.title.ids.tmdb)
  const name = pick ? (meta?.name ?? pick.title.name ?? 'Untitled') : 'Nothing on yet'
  const evening = useEvening()
  const [on, setOn] = useState(false)
  useEffect(() => {
    const t = setTimeout(() => setOn(true), 150)
    return () => clearTimeout(t)
  }, [])
  const label = `A television on a sideboard${pick ? ` showing ${name}` : ''}, with a lamp ${evening ? 'on and the moon' : 'off and the sun'} in the window.`
  const art = (
    <svg
      viewBox="0 0 440 300"
      className={evening ? `${styles.room} ${styles.evening}` : styles.room}
      role="img"
      aria-label={label}
    >
      <g className={styles.window}>
        <rect x="18" y="26" width="112" height="132" rx="3" />
        <path d="M74 26v132M18 92h112" />
        {evening ? (
          <>
            <path d="M50 46a14 14 0 1 0 14 20a11 11 0 1 1 -14 -20z" className={styles.moon} />
            <path d="M100 48v8M96 52h8M108 112v6M105 115h6" />
          </>
        ) : (
          <>
            <circle cx="48" cy="58" r="11" className={styles.sun} />
            <path d="M48 40v-5M48 76v5M30 58h-5M66 58h5M35 45l-3-3M61 71l3 3M61 45l3-3M35 71l-3 3" />
          </>
        )}
      </g>
      <g className={on ? styles.lit : undefined}>
        <path d="M398 272v-136M384 272h28" />
        <path d="M374 136h48l-10 -40h-28z" className={styles.shade} />
        <path d="M384 148l-8 14M398 150v16M412 148l8 14" className={styles.rays} />
      </g>
      <path d="M8 272h424" className={styles.floor} />
      <g className={styles.sideboard}>
        <rect x="132" y="200" width="214" height="56" rx="3" />
        <path d="M239 200v56M150 228h70M258 228h70M146 256l-4 16M332 256l4 16" />
      </g>
      <g transform="translate(150 38) scale(0.75)">
        <Television still={image(meta?.backdrop, 'w300')} poster={image(meta?.poster, 'w342')} name={name} on={on} />
      </g>
    </svg>
  )
  if (!pick?.title.slug) return <div className={styles.art}>{art}</div>
  return (
    <TitleLink type={pick.kind} slug={pick.title.slug} className={styles.art}>
      {art}
    </TitleLink>
  )
}

function Block({ title, to, more, children }: { title: string; to?: string; more?: string; children: ReactNode }) {
  return (
    <section className={styles.section}>
      <h2 className={styles.sectionTitle}>{title}</h2>
      <ol className={styles.rows}>{children}</ol>
      {to && more && (
        <Link to={to} className={styles.more}>
          {more}
        </Link>
      )}
    </section>
  )
}

function Row({ kind, title, detail }: { kind: 'movie' | 'show'; title: Title; detail: string }) {
  const meta = useDetails(kind, title.ids.tmdb)
  const name = meta?.name ?? title.name ?? 'Untitled'
  return (
    <li className={styles.row}>
      <Cover id={title.ids.tethr ?? 0} name={name} poster={meta?.poster} size="s" />
      <TitleLink type={kind} slug={title.slug} className={styles.name}>
        {name}
      </TitleLink>
      <span className={styles.detail}>{detail}</span>
    </li>
  )
}

function PeopleYouFollow({ profileID }: { profileID: number }) {
  const activity = useQuery({
    queryKey: ['following-activity', profileID],
    queryFn: () => load(api.GET('/v1/following/activity', { params: { query: { profile_id: profileID } } })),
  })
  if (activity.isError) {
    return (
      <Block title="People you follow">
        <li className={styles.row}>
          <span className={styles.detail}>Tethr couldn’t load what they’ve watched. Try again in a moment.</span>
        </li>
      </Block>
    )
  }
  if (!activity.data?.length) return null
  return (
    <Block title="People you follow">
      {activity.data.slice(0, 6).map((a) => (
        <Followed
          key={`${a.username}-${a.kind}-${a.item.title.ids.tethr}-${a.item.episode?.ids.tethr}-${a.day}`}
          a={a}
        />
      ))}
    </Block>
  )
}

function Followed({ a }: { a: components['schemas']['FollowedActivity'] }) {
  const kind = kindOf(a.item)
  const meta = useDetails(kind, a.item.title.ids.tmdb)
  const name = meta?.name ?? a.item.title.name ?? 'Untitled'
  const who = a.name ?? `@${a.username}`
  return (
    <li className={styles.row}>
      <span className={styles.initial} aria-hidden="true">
        {who.replace('@', '').slice(0, 1)}
      </span>
      <span className={styles.sentence}>
        <Link to="/@{$username}" params={{ username: a.username }} className={styles.inline}>
          <strong>{who}</strong>
        </Link>{' '}
        {a.kind === 'rating' ? 'rated' : 'watched'}{' '}
        <TitleLink type={kind} slug={a.item.title.slug} className={styles.inline}>
          {name}
        </TitleLink>
        {a.item.episode ? `, ${ep(a.item.episode.season, a.item.episode.number)}` : ''}
        {a.kind === 'rating' && a.rating ? (
          <>
            {' '}
            <Rated rating={a.rating} small />
          </>
        ) : null}
      </span>
      <span className={styles.detail}>{dayLabel(`${a.day}T12:00:00`)}</span>
    </li>
  )
}

function Housemate({ profile }: { profile: Profile }) {
  const last = useQuery({
    queryKey: ['history', profile.id, 'latest'],
    queryFn: async () =>
      (await load(api.GET('/v1/history', { params: { query: { profile_id: profile.id, limit: 1 } } }))).items[0] ??
      null,
  })
  const w = last.data
  const kind = w ? kindOf(w.item) : 'show'
  const meta = useDetails(kind, w?.item.title.ids.tmdb)
  if (last.isPending || last.isError) return null
  if (!w) {
    return (
      <li className={styles.row}>
        <span className={styles.initial} aria-hidden="true">
          {profile.name.slice(0, 1)}
        </span>
        <span className={styles.name}>{profile.name}</span>
        <span className={styles.detail}>Hasn’t watched anything yet</span>
      </li>
    )
  }
  const name = meta?.name ?? w.item.title.name ?? 'Untitled'
  return (
    <li className={styles.row}>
      <span className={styles.initial} aria-hidden="true">
        {profile.name.slice(0, 1)}
      </span>
      <span className={styles.sentence}>
        <strong>{profile.name}</strong> watched{' '}
        <TitleLink type={kind} slug={w.item.title.slug} className={styles.inline}>
          {name}
        </TitleLink>
        {w.item.episode ? `, ${ep(w.item.episode.season, w.item.episode.number)}` : ''}
      </span>
      <span className={styles.detail}>{playedAgo(w)}</span>
    </li>
  )
}

function Month({
  y,
  recent,
}: {
  y: components['schemas']['Year']
  recent: { items: components['schemas']['Watch'][]; total: number }
}) {
  const { profile } = useWatching()
  const now = new Date()
  const first = Math.round(
    (Date.UTC(now.getFullYear(), now.getMonth(), 1) - Date.UTC(now.getFullYear(), 0, 1)) / 86400000,
  )
  const days = y.days.slice(first)
  const plays = days.reduce((n, d) => n + d.plays, 0)
  const counts = new Map<number, { n: number; watch: components['schemas']['Watch'] }>()
  for (const w of recent.items) {
    const at = new Date(w.watched_at)
    if (w.precision === 'none' || at.getMonth() !== now.getMonth() || at.getFullYear() !== now.getFullYear()) continue
    const id = w.item.title.ids.tethr ?? 0
    const c = counts.get(id)
    counts.set(id, { n: (c?.n ?? 0) + 1, watch: c?.watch ?? w })
  }
  const oldest = recent.items[recent.items.length - 1]
  const whole =
    recent.total <= recent.items.length || (!!oldest && new Date(oldest.watched_at).getMonth() !== now.getMonth())
  const leader = [...counts.values()].sort((a, b) => b.n - a.n)[0]
  const top = whole && leader && leader.n > 1 && leader.n * 3 >= plays ? leader.watch : undefined
  const kind = top ? kindOf(top.item) : 'show'
  const meta = useDetails(kind, top?.item.title.ids.tmdb)
  if (plays === 0) return null
  const month = now.toLocaleDateString('en-GB', { month: 'long' })
  return (
    <section className={styles.section}>
      <h2 className={styles.sectionTitle}>{month} so far</h2>
      <p className={styles.month}>
        <strong>{plural(plays, 'play')}</strong> this month
        {top && (
          <>
            , mostly{' '}
            <TitleLink type={kind} slug={top.item.title.slug} className={styles.inline}>
              {meta?.name ?? top.item.title.name ?? 'Untitled'}
            </TitleLink>
          </>
        )}
        .
      </p>
      <Link
        to="/@{$username}/$year"
        params={{ username: profile.username, year: String(y.year) }}
        className={styles.more}
      >
        {y.year} so far
      </Link>
    </section>
  )
}

function GetStarted() {
  return (
    <section className={styles.section}>
      <h2 className={styles.sectionTitle}>Getting started</h2>
      <ol className={styles.steps}>
        <li>
          <strong>Bring your history.</strong> Tethr reads the export file from your old tracker.{' '}
          <Link to="/account/$section" params={{ section: 'import' }} className={styles.inline}>
            Import a file
          </Link>
        </li>
        <li>
          <strong>Connect a player.</strong> Sign in on your TV and enter the code it shows, or log plays from your own
          media server.{' '}
          <Link to="/activate" className={styles.inline}>
            Enter a TV code
          </Link>{' '}
          or{' '}
          <Link to="/media-servers" className={styles.inline}>
            set up a media server
          </Link>
        </li>
      </ol>
    </section>
  )
}

const daySeed = () => {
  const d = new Date()
  return d.getFullYear() * 400 + d.getMonth() * 32 + d.getDate()
}

const shuffleKey = (id: number, seed: number) => ((id ^ seed) * 2654435761) % 4294967296

function Shelf({
  title,
  note,
  to,
  more,
  children,
}: {
  title: string
  note?: ReactNode
  to?: string
  more?: string
  children: ReactNode
}) {
  const [ref, seen] = useSeen<HTMLElement>()
  return (
    <section ref={ref} className={styles.section} data-seen={seen || undefined}>
      <h2 className={styles.sectionTitle}>{title}</h2>
      {note && <p className={styles.note}>{note}</p>}
      {children}
      {to && more && (
        <Link to={to} className={styles.more}>
          {more}
        </Link>
      )}
    </section>
  )
}

function Poster({ kind, title, note, index }: { kind: 'movie' | 'show'; title: Title; note: string; index: number }) {
  const meta = useDetails(kind, title.ids.tmdb)
  const name = meta?.name ?? title.name ?? 'Untitled'
  return (
    <li className={styles.poster} style={{ '--i': index } as CSSProperties}>
      <TitleLink type={kind} slug={title.slug} className={styles.posterLink}>
        <Cover id={title.ids.tethr ?? index} name={name} poster={meta?.poster} size="l" />
        <span className={styles.posterName}>{name}</span>
        <span className={styles.posterNote}>{note}</span>
      </TitleLink>
    </li>
  )
}

function OnYourWatchlist({ profileID, skip }: { profileID: number; skip: Set<number> }) {
  const listed = useQuery({
    queryKey: ['watchlist', profileID],
    queryFn: () => load(api.GET('/v1/watchlist', { params: { query: { profile_id: profileID } } })),
  })
  const seed = daySeed()
  const titles = new Set<number>(skip)
  const picks = [...(listed.data ?? [])]
    .sort((a, b) => shuffleKey(a.id, seed) - shuffleKey(b.id, seed))
    .filter((l) => {
      const id = l.item.title.ids.tethr ?? 0
      if (titles.has(id)) return false
      titles.add(id)
      return true
    })
    .slice(0, 4)
  if (!picks.length) return null
  return (
    <Shelf title="From your watchlist" note="A few picks, shuffled each day." to="/watchlist" more="Your watchlist">
      <ul className={styles.posters}>
        {picks.map((l, i) => (
          <Poster key={l.id} kind={kindOf(l.item)} title={l.item.title} note={`Added ${ago(l.listed_at)}`} index={i} />
        ))}
      </ul>
    </Shelf>
  )
}

function TopTen({ profileID }: { profileID: number }) {
  const popular = useQuery({
    queryKey: ['popular', profileID],
    queryFn: () => load(api.GET('/v1/popular', { params: { query: { profile_id: profileID } } })),
  })
  if (!popular.data?.length) return null
  return (
    <Shelf title="Popular on Tethr this week" note="What the most households played in the last seven days.">
      <ol className={styles.chart}>
        {popular.data.map((p, i) => (
          <Ranked
            key={p.item.title.ids.tethr}
            rank={i + 1}
            kind={kindOf(p.item)}
            title={p.item.title}
            households={p.households}
          />
        ))}
      </ol>
    </Shelf>
  )
}

function Ranked({
  rank,
  kind,
  title,
  households,
}: {
  rank: number
  kind: 'movie' | 'show'
  title: Title
  households: number
}) {
  const meta = useDetails(kind, title.ids.tmdb)
  const name = meta?.name ?? title.name ?? 'Untitled'
  return (
    <li
      className={rank === 1 ? `${styles.ranked} ${styles.first}` : styles.ranked}
      style={{ '--i': rank } as CSSProperties}
    >
      <span className={styles.rank} aria-hidden="true">
        {rank}
      </span>
      <TitleLink type={kind} slug={title.slug} className={styles.posterLink}>
        <Cover id={title.ids.tethr ?? rank} name={name} poster={meta?.poster} size="l" />
        <span className={styles.posterName}>
          <span className={styles.hidden}>{rank}. </span>
          {name}
        </span>
        <span className={styles.posterNote}>{households}+ households</span>
      </TitleLink>
    </li>
  )
}

function Trending() {
  const trending = useTrending()
  if (!trending.data?.length) return null
  return (
    <Shelf title="Trending this week" note="What’s trending on TMDB.">
      <ul className={styles.stills}>
        {trending.data.map((t, i) => (
          <li key={`${t.type}-${t.tmdb}`} className={styles.still} style={{ '--i': i } as CSSProperties}>
            <TitleLink type={t.type} slug={`tmdb-${t.tmdb}`} className={styles.posterLink}>
              <span className={styles.frame}>
                {t.backdrop || t.poster ? (
                  <img src={image(t.backdrop ?? t.poster ?? undefined, 'w500')} alt="" loading="lazy" />
                ) : (
                  <span className={styles.blank}>{t.name}</span>
                )}
              </span>
              <span className={styles.posterName}>{t.name}</span>
              <span className={styles.posterNote}>
                {t.type === 'movie' ? 'Film' : 'Show'}
                {t.year ? `, ${t.year}` : ''}
              </span>
            </TitleLink>
          </li>
        ))}
      </ul>
    </Shelf>
  )
}

const listFloor = 3

function ListsPeopleFollow({ profileID }: { profileID: number }) {
  const lists = useQuery({
    queryKey: ['public-lists', profileID, 'popular'],
    queryFn: () =>
      load(api.GET('/v1/public-lists', { params: { query: { profile_id: profileID, order: 'popular', limit: 20 } } })),
  })
  const followed = (lists.data?.lists ?? []).filter((l) => l.follower_count > 1 && l.access !== 'mine')
  if (followed.length < listFloor) return null
  return (
    <Shelf title="Lists people follow" to="/lists/browse" more="Browse lists">
      <ul className={styles.lists}>
        {followed.slice(0, 4).map((l, i) => (
          <li key={l.id} className={styles.poster} style={{ '--i': i } as CSSProperties}>
            <Link to="/@{$username}/lists/$slug" params={listParams(l)} className={styles.posterLink}>
              <ListCover items={l.cover ?? []} size="l" />
              <span className={styles.posterName}>{l.name}</span>
              <span className={styles.posterNote}>
                From {ownerName(l)}, {plural(l.follower_count, 'follower')}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </Shelf>
  )
}
