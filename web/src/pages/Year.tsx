import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { type CSSProperties, createContext, type ReactNode, useContext, useEffect, useRef, useState } from 'react'
import { api } from '../api/client'
import type { components } from '../api/schema'
import { Cover } from '../components/Cover'
import { useWatching } from '../components/Shell'
import { Slip, SlipBody } from '../components/Slip'
import { Television } from '../components/Television'
import { TitleLink } from '../components/TitleLink'
import { countries, genres, languages } from '../facts'
import { duration, ep, plural } from '../format'
import { useNear } from '../near'
import { image, useDetails } from '../tmdb'
import styles from './Year.module.css'

type Summary = components['schemas']['Year']
type Title = components['schemas']['Title']
type Watch = components['schemas']['Watch']
type Slice = components['schemas']['StatsSlice']

const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
const wallSize = 36
const months = Array.from({ length: 12 }, (_, m) => m)
const dates = Array.from({ length: 31 }, (_, d) => d + 1)
const clock24 = Array.from({ length: 24 }, (_, h) => h)

const utc = (date: string) => new Date(`${date}T00:00:00Z`)
const dayName = (date: string, options: Intl.DateTimeFormatOptions) =>
  utc(date).toLocaleDateString('en-GB', { timeZone: 'UTC', ...options })
const hourName = (h: number) => (h === 0 ? 'midnight' : h === 12 ? 'noon' : h < 12 ? `${h}am` : `${h - 12}pm`)
const spin = (id: number, by: number) => (((id * 2654435761) % 1000) / 1000 - 0.5) * by
const kindOf = (t: { type?: string }) => (t.type === 'movie' ? 'movie' : 'show')

export function useSeen<T extends Element>() {
  const ref = useRef<T>(null)
  const [seen, setSeen] = useState(false)
  useEffect(() => {
    const el = ref.current
    if (!el || seen) return
    if (!('IntersectionObserver' in window)) {
      setSeen(true)
      return
    }
    const watch = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setSeen(true)
          watch.disconnect()
        }
      },
      { rootMargin: '0px 0px -12% 0px' },
    )
    watch.observe(el)
    return () => watch.disconnect()
  }, [seen])
  return [ref, seen] as const
}

const Seen = createContext(false)

const you = { they: 'you', They: 'You', their: 'your', Their: 'Your', theyve: 'you’ve', theyd: 'you’d' }
const them = { they: 'they', They: 'They', their: 'their', Their: 'Their', theyve: 'they’ve', theyd: 'they’d' }
const Who = createContext(you)

type Picked = { title: string; ids: number[]; day?: boolean }
const Pick = createContext<(p: Picked) => void>(() => {})

function Section({ title, className, children }: { title: string; className?: string; children: ReactNode }) {
  const [ref, seen] = useSeen<HTMLElement>()
  return (
    <section ref={ref} className={`${styles.section} ${className ?? ''}`} data-seen={seen || undefined}>
      <h2 className={styles.sectionTitle}>{title}</h2>
      <Seen.Provider value={seen}>{children}</Seen.Provider>
    </section>
  )
}

function CountUp({ to }: { to: number }) {
  const [shown, setShown] = useState(to)
  useEffect(() => {
    if (to < 10 || matchMedia('(prefers-reduced-motion: reduce)').matches) {
      setShown(to)
      return
    }
    let frame = 0
    const start = performance.now()
    const tick = (now: number) => {
      const t = Math.min(1, (now - start) / 1100)
      setShown(Math.round(to * (1 - (1 - t) ** 3)))
      if (t < 1) frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(frame)
  }, [to])
  return <>{shown.toLocaleString('en-GB')}</>
}

function Marked({ children }: { children: ReactNode }) {
  return (
    <span className={styles.marked}>
      <span className={styles.ink} aria-hidden="true" />
      <span className={styles.markedText}>{children}</span>
    </span>
  )
}

export function useYear(profileID: number, year: number) {
  return useQuery({
    queryKey: ['year', profileID, year, zone],
    queryFn: async () => {
      const ask = (tz?: string) =>
        year === 0
          ? api.GET('/v1/stats', { params: { query: { profile_id: profileID, tz } } })
          : api.GET('/v1/years/{year}', { params: { path: { year }, query: { profile_id: profileID, tz } } })
      let answer = await ask(zone)
      if (answer.error?.code === 'invalid_time_zone') answer = await ask()
      if (answer.error?.code === 'not_started') return null
      if (answer.error) throw answer.error
      return answer.data
    },
  })
}

function useTheirYear(username: string, year: number, profileID?: number) {
  return useQuery({
    queryKey: ['their-year', username, profileID ?? 0, year],
    queryFn: async () => {
      const query = profileID ? { profile_id: profileID } : {}
      const { data, error, response } =
        year === 0
          ? await api.GET('/v1/users/{username}/stats', { params: { path: { username }, query } })
          : await api.GET('/v1/users/{username}/years/{year}', { params: { path: { username, year }, query } })
      if (response.status === 404) return null
      if (response.status === 403) return 'hidden' as const
      if (error) throw error
      return data
    },
  })
}

export function YearPage({ year }: { year: number }) {
  const { profile } = useWatching()
  return <YearView summary={useYear(profile.id, year)} year={year} username={profile.username} w={you} />
}

export function TheirYearPage({ year, username, profileID }: { year: number; username: string; profileID?: number }) {
  return <YearView summary={useTheirYear(username, year, profileID)} year={year} username={username} w={them} />
}

function YearView({
  summary,
  year,
  username,
  w,
}: {
  summary: { isPending: boolean; isError: boolean; data?: Summary | null | 'hidden' }
  year: number
  username: string
  w: typeof you
}) {
  const all = year === 0
  const current = year === new Date().getFullYear()
  const heading = all ? 'All time' : current ? `${year} so far` : String(year)
  const [picked, setPicked] = useState<Picked | null>(null)

  if (summary.isPending) {
    return (
      <div className={styles.page}>
        <h2 className={styles.title}>{heading}</h2>
        <p className={styles.lead}>Adding up {all ? `everything ${w.theyve} watched` : `${w.their} year`}…</p>
      </div>
    )
  }
  if (summary.isError) {
    return (
      <div className={styles.page}>
        <h2 className={styles.title}>{heading}</h2>
        <p className={styles.lead}>Tethr couldn’t add this up. Try again in a moment.</p>
      </div>
    )
  }
  if (summary.data === 'hidden') {
    return (
      <div className={styles.page}>
        <h2 className={styles.title}>{heading}</h2>
        <p className={styles.lead}>Their stats aren’t shown to you.</p>
      </div>
    )
  }
  if (!summary.data) {
    return (
      <div className={styles.page}>
        <h2 className={styles.title}>{all ? heading : year}</h2>
        <p className={styles.lead}>{all ? 'There’s nobody with that username.' : 'That year hasn’t started yet.'}</p>
      </div>
    )
  }
  const y = summary.data
  const others = y.years.filter((n) => n !== year)

  return (
    <Who.Provider value={w}>
      <Pick.Provider value={setPicked}>
        <div className={styles.page}>
          <title>{`${heading} · Tethr`}</title>
          <header className={styles.head}>
            <h2 className={styles.title}>{heading}</h2>
            {all ? <LeadAll y={y} /> : <Lead y={y} current={current} />}
            {(others.length > 0 || !all) && (
              <p className={styles.years}>
                <span className={styles.faint}>{all ? 'Years' : 'Other years'}</span>
                {!all && (
                  <Link to="/@{$username}/$year" params={{ username, year: 'all' }} className={styles.yearLink}>
                    All time
                  </Link>
                )}
                {others.map((n) => (
                  <Link
                    key={n}
                    to="/@{$username}/$year"
                    params={{ username, year: String(n) }}
                    className={styles.yearLink}
                  >
                    {n}
                  </Link>
                ))}
              </p>
            )}
          </header>

          {y.plays > 0 && (
            <>
              {all ? (
                y.by_year.length > 1 && (
                  <Section title="Year by year">
                    <ByYear y={y} username={username} />
                  </Section>
                )
              ) : (
                <Section title="The year on one page">
                  <p className={styles.small}>
                    Each square is a day. The brighter it is, the longer {w.they} watched. Pick a day to see what was
                    on.
                  </p>
                  <Planner y={y} />
                </Section>
              )}

              <Section title={`Everything ${w.they} watched`} className={styles.wallSection}>
                <Wall y={y} />
              </Section>

              {(y.first || y.latest) && (
                <Section title="On the box">
                  <div className={styles.tellies}>
                    {y.first && (
                      <Telly
                        watch={y.first}
                        label={all ? 'First ever' : current ? 'First this year' : `First of ${year}`}
                      />
                    )}
                    {y.latest && y.latest.id !== y.first?.id && (
                      <Telly watch={y.latest} label={all || current ? 'Most recent' : `Last of ${year}`} />
                    )}
                  </div>
                </Section>
              )}

              <div className={styles.columns}>
                {y.shows.length > 0 && (
                  <Section title="Most watched">
                    <TopShows shows={y.shows.slice(0, 10)} />
                  </Section>
                )}
                {y.hours.some((n) => n > 0) && (
                  <Section title={`When ${w.they} press play`}>
                    <Hours hours={y.hours} />
                  </Section>
                )}
              </div>

              <div className={styles.columns}>
                {y.busiest && (
                  <Section title="Biggest day">
                    <Busiest day={y.busiest} timed={timed(y)} />
                  </Section>
                )}
                {y.run.days > 1 && y.run.from && (
                  <Section title="Longest run">
                    <Run days={y.run.days} from={y.run.from} />
                  </Section>
                )}
              </div>

              <Breakdowns y={y} />

              {!all && y.film_plays.length > 0 && (
                <Section title="Films, in order">
                  <Films films={y.film_plays} />
                </Section>
              )}
            </>
          )}
        </div>
        <PickedSlip y={y} picked={picked} when={all ? 'all time' : heading} onClose={() => setPicked(null)} />
      </Pick.Provider>
    </Who.Provider>
  )
}

function both(a: string | false, b: string | false) {
  if (a && b) {
    return (
      <>
        <strong>{a}</strong> and <strong>{b}</strong>
      </>
    )
  }
  return <strong>{a || b}</strong>
}

const timed = (y: Summary) => y.minutes > 0 && y.plays_without_length * 2 <= y.plays

function Lead({ y, current }: { y: Summary; current: boolean }) {
  const w = useContext(Who)
  if (y.plays === 0) {
    return (
      <p className={styles.lead}>
        {current ? 'Nothing played yet this year.' : `Nothing was played in ${y.year}.`}
        {w === you && ' Everything your apps log, and anything you import, adds up here.'}
      </p>
    )
  }
  const hours = Math.round(y.minutes / 60)
  const active = y.days.filter((d) => d.plays > 0).length
  return (
    <p className={styles.lead}>
      {current ? `Since 1 January ${w.theyve} watched` : `In ${y.year} ${w.they} watched`}{' '}
      {timed(y) && (
        <>
          about{' '}
          <strong>
            <Marked>{hours >= 2 ? <CountUp to={hours} /> : duration(y.minutes)}</Marked>
            {hours >= 2 && ' hours'}
          </strong>
          :{' '}
        </>
      )}
      {both(y.episodes > 0 && plural(y.episodes, 'episode'), y.films > 0 && plural(y.films, 'film'))}, on {active} of{' '}
      {y.days.length} days.{' '}
      {y.new_shows > 0 && (
        <>
          {w.They} started <strong>{plural(y.new_shows, 'new show')}</strong>
          {y.rewatched > 0 ? ' and went back to ' : '. '}
        </>
      )}
      {y.rewatched > 0 && (
        <>
          {y.new_shows > 0 ? '' : `${w.They} went back to `}
          {plural(y.rewatched, 'thing')} {w.theyd} seen before.{' '}
        </>
      )}
      {y.run.days > 1 && (
        <>
          {w.Their} longest run was <strong>{y.run.days} days</strong> in a row.
        </>
      )}
    </p>
  )
}

const level = (d: { plays: number; minutes: number }) =>
  d.plays === 0 ? 0 : d.minutes < 60 ? 1 : d.minutes < 120 ? 2 : d.minutes < 240 ? 3 : 4

function Planner({ y }: { y: Summary }) {
  const box = useRef<HTMLDivElement>(null)
  const [tip, setTip] = useState<{ x: number; y: number; text: string } | null>(null)
  const start = Date.UTC(y.year, 0, 1)
  const shown = months.filter((m) => Date.UTC(y.year, m, 1) <= utc(y.through).getTime())
  const show = (e: React.PointerEvent, text: string) => {
    const r = e.currentTarget.getBoundingClientRect()
    const b = box.current?.getBoundingClientRect()
    if (b) setTip({ x: r.left + r.width / 2 - b.left, y: r.top - b.top, text })
  }
  const pick = useContext(Pick)

  return (
    <div className={styles.plannerScroll}>
      <div className={styles.planner} ref={box} onPointerLeave={() => setTip(null)}>
        <div className={`${styles.plannerRow} ${styles.dates}`} aria-hidden="true">
          <span />
          {dates.map((n) => (
            <span key={n}>{n}</span>
          ))}
        </div>
        {shown.map((m) => {
          const length = new Date(Date.UTC(y.year, m + 1, 0)).getUTCDate()
          return (
            <div key={m} className={styles.plannerRow}>
              <span className={styles.month} aria-hidden="true">
                {new Date(Date.UTC(y.year, m, 1)).toLocaleDateString('en-GB', { month: 'short', timeZone: 'UTC' })}
              </span>
              {dates.map((n) => {
                const d = n - 1
                const at = Date.UTC(y.year, m, n)
                const index = Math.round((at - start) / 86400000)
                const day = y.days[index]
                if (d >= length || !day)
                  return <span key={n} className={`${styles.day} ${styles.none}`} aria-hidden="true" />
                const weekday = new Date(at).getUTCDay()
                const label = new Date(at).toLocaleDateString('en-GB', {
                  weekday: 'short',
                  day: 'numeric',
                  month: 'short',
                  timeZone: 'UTC',
                })
                const text = day.plays
                  ? `${label}: ${plural(day.plays, 'play')}${day.minutes ? `, ${duration(day.minutes)}` : ''}`
                  : `${label}: nothing`
                const look = `${styles.day} ${styles[`l${level(day)}`] ?? ''} ${weekday === 0 || weekday === 6 ? styles.weekend : ''}`
                if (!day.plays) {
                  return (
                    <span
                      key={n}
                      className={look}
                      style={{ '--i': index } as CSSProperties}
                      onPointerEnter={(e) => show(e, text)}
                      aria-hidden="true"
                    />
                  )
                }
                return (
                  <button
                    key={n}
                    type="button"
                    className={`${look} ${styles.dayButton}`}
                    style={{ '--i': index } as CSSProperties}
                    onPointerEnter={(e) => show(e, text)}
                    aria-label={text}
                    onClick={() =>
                      pick({
                        title: new Date(at).toLocaleDateString('en-GB', {
                          weekday: 'long',
                          day: 'numeric',
                          month: 'long',
                          year: 'numeric',
                          timeZone: 'UTC',
                        }),
                        ids: day.titles,
                        day: true,
                      })
                    }
                  />
                )
              })}
            </div>
          )
        })}
        {tip && (
          <span className={styles.tip} style={{ left: tip.x, top: tip.y }}>
            {tip.text}
          </span>
        )}
      </div>
    </div>
  )
}

type Tile = { title: Title; kind: 'movie' | 'show'; note: string }

function Wall({ y }: { y: Summary }) {
  const w = useContext(Who)
  const tiles: Tile[] = y.shows.map((s) => ({
    title: s.show,
    kind: 'show',
    note: plural(s.episodes, 'episode'),
  }))
  const films = new Set<number>()
  for (const f of y.film_plays) {
    const id = f.film.ids.tethr ?? 0
    if (films.has(id)) continue
    films.add(id)
    tiles.push({ title: f.film, kind: 'movie', note: 'Film' })
  }
  const more = tiles.length - wallSize
  return (
    <>
      <p className={styles.small}>
        {both(y.shows.length > 0 && plural(y.shows.length, 'show'), films.size > 0 && plural(films.size, 'film'))}
        {y.shows.length > 0 && films.size > 0
          ? `: the shows ${w.they} played most, then the films in the order ${w.they} saw them.`
          : '.'}
      </p>
      <ul className={styles.wall}>
        {tiles.slice(0, wallSize).map((t, i) => (
          <WallTile key={`${t.kind}-${t.title.ids.tethr}`} tile={t} index={i} />
        ))}
      </ul>
      {more > 0 && <p className={styles.small}>And {plural(more, 'more title')}.</p>}
    </>
  )
}

function WallTile({ tile, index }: { tile: Tile; index: number }) {
  const [ref, near] = useNear<HTMLLIElement>()
  const meta = useDetails(tile.kind, tile.title.ids.tmdb, near)
  const id = tile.title.ids.tethr ?? index
  const name = meta?.name ?? tile.title.name ?? 'Untitled'
  return (
    <li
      ref={ref}
      className={styles.tile}
      style={{ '--i': index, '--r': `${spin(id, 7).toFixed(2)}deg` } as CSSProperties}
    >
      <TitleLink type={tile.kind} slug={tile.title.slug} className={styles.tileLink}>
        <Cover id={id} name={name} poster={meta?.poster} />
        <span className={styles.tileName}>{name}</span>
        <span className={styles.tileNote}>{tile.note}</span>
      </TitleLink>
    </li>
  )
}

function Telly({ watch, label }: { watch: Watch; label: string }) {
  const item = watch.item
  const meta = useDetails(kindOf(item), item.title.ids.tmdb)
  const name = meta?.name ?? item.title.name ?? 'Untitled'
  const poster = image(meta?.poster, 'w342')
  const when =
    watch.precision === 'day'
      ? new Date(watch.watched_at).toLocaleDateString('en-GB', { day: 'numeric', month: 'long', timeZone: 'UTC' })
      : new Date(watch.watched_at).toLocaleString('en-GB', {
          day: 'numeric',
          month: 'long',
          hour: '2-digit',
          minute: '2-digit',
        })
  const seen = useContext(Seen)
  return (
    <figure className={styles.telly}>
      <svg viewBox="0 0 240 230" className={styles.tellySet} role="img" aria-label={`${name} on an old television`}>
        <Television still={image(meta?.backdrop, 'w300')} poster={poster} name={name} on={seen} />
      </svg>
      <figcaption>
        <span className={styles.faint}>{label}</span>
        <TitleLink type={kindOf(item)} slug={item.title.slug} className={styles.tellyName}>
          {name}
        </TitleLink>
        <span className={styles.small}>
          {item.episode ? `${ep(item.episode.season, item.episode.number)}, ` : ''}
          {when}
        </span>
      </figcaption>
    </figure>
  )
}

function TopShows({ shows }: { shows: Summary['shows'] }) {
  const most = Math.max(1, ...shows.map((s) => s.episodes))
  return (
    <ol className={styles.top}>
      {shows.map((s, i) => (
        <TopShow key={s.show.ids.tethr} show={s} rank={i + 1} share={s.episodes / most} />
      ))}
    </ol>
  )
}

function TopShow({ show, rank, share }: { show: Summary['shows'][number]; rank: number; share: number }) {
  const [ref, near] = useNear<HTMLLIElement>()
  const meta = useDetails('show', show.show.ids.tmdb, near)
  return (
    <li ref={ref} className={styles.topRow} style={{ '--i': rank, '--share': share } as CSSProperties}>
      <span className={styles.rank}>{rank}</span>
      <span className={styles.topMain}>
        <TitleLink type="show" slug={show.show.slug} className={styles.topName}>
          {meta?.name ?? show.show.name ?? 'Untitled'}
        </TitleLink>
        <span className={styles.bar} aria-hidden="true" />
      </span>
      <span className={styles.topNum}>{plural(show.episodes, 'episode')}</span>
    </li>
  )
}

function Hours({ hours }: { hours: number[] }) {
  const most = Math.max(...hours)
  const peak = hours.indexOf(most)
  const verdict =
    peak >= 21 || peak < 4
      ? 'A night owl, then.'
      : peak >= 17
        ? 'Evenings, mostly.'
        : peak >= 12
          ? 'An afternoon watcher.'
          : 'An early riser.'
  return (
    <div className={styles.hours}>
      <p className={styles.quiet}>
        Most plays start around <strong>{hourName(peak)}</strong>. {verdict}
      </p>
      <div
        className={styles.hoursPlot}
        role="img"
        aria-label={`Plays by the hour they started, most around ${hourName(peak)}.`}
      >
        {clock24.map((h) => (
          <span key={h} className={styles.hour} title={`${hourName(h)}: ${plural(hours[h] ?? 0, 'play')}`}>
            <span
              className={h === peak ? `${styles.hourBar} ${styles.peak}` : styles.hourBar}
              style={
                {
                  '--i': h,
                  height: `${Math.max(hours[h] ? 4 : 1.5, ((hours[h] ?? 0) / most) * 100)}%`,
                } as CSSProperties
              }
            />
          </span>
        ))}
      </div>
      <div className={styles.axis} aria-hidden="true">
        <span>00</span>
        <span>06</span>
        <span>12</span>
        <span>18</span>
        <span>23</span>
      </div>
    </div>
  )
}

function Busiest({ day, timed }: { day: NonNullable<Summary['busiest']>; timed: boolean }) {
  const w = useContext(Who)
  const item = day.item
  const kind = kindOf(item)
  const meta = useDetails(kind, item.title.ids.tmdb)
  const name = meta?.name ?? item.title.name ?? 'Untitled'
  const others = day.plays - day.item_plays
  return (
    <div className={styles.busiest}>
      <div className={styles.busiestArt}>
        <Cover id={item.title.ids.tethr ?? 0} name={name} poster={meta?.poster} size="l" />
        <span className={styles.stamp} aria-hidden="true">
          {dayName(day.date, { day: 'numeric', month: 'short' })}
        </span>
      </div>
      <p className={styles.busiestText}>
        <strong>{dayName(day.date, { weekday: 'long', day: 'numeric', month: 'long' })}.</strong>{' '}
        {kind === 'movie' ? `${w.They} watched ` : `${w.They} played ${plural(day.item_plays, 'episode')} of `}
        <TitleLink type={kind} slug={item.title.slug} className={styles.inlineLink}>
          {name}
        </TitleLink>
        {others > 0 ? ` and ${plural(others, 'other thing')}` : ''}
        {timed && day.minutes ? `, ${duration(day.minutes)} in all.` : '.'}
      </p>
    </div>
  )
}

function Run({ days, from }: { days: number; from: string }) {
  const drawn = Math.min(days, 60)
  const strokes = Array.from({ length: drawn }, (_, i) => i)
  const width = Math.ceil(drawn / 5) * 46
  return (
    <div className={styles.run}>
      <svg
        viewBox={`0 0 ${width} 56`}
        width={width * 1.4}
        height={78}
        className={styles.tally}
        role="img"
        aria-label={`${days} tally marks`}
      >
        {strokes.map((i) => {
          const g = Math.floor(i / 5)
          const x = g * 46 + 6 + (i % 5) * 8
          const d = i % 5 === 4 ? `M${g * 46 + 2} 40L${g * 46 + 40} 14` : `M${x} 8L${x + 1} 48`
          return <path key={i} d={d} style={{ '--i': i } as CSSProperties} />
        })}
      </svg>
      <p className={styles.quiet}>
        <strong>{days} days</strong> in a row from {dayName(from, { day: 'numeric', month: 'long' })}, with something
        played every one of them{days > drawn ? `. The first ${drawn} are marked here.` : '.'}
      </p>
    </div>
  )
}

function Films({ films }: { films: Summary['film_plays'] }) {
  return (
    <ol className={styles.films}>
      {films.map((f, i) => (
        <FilmRow key={`${f.film.ids.tethr}-${f.watched_at}`} film={f} index={i} />
      ))}
    </ol>
  )
}

function FilmRow({ film, index }: { film: Summary['film_plays'][number]; index: number }) {
  const [ref, near] = useNear<HTMLLIElement>()
  const meta = useDetails('movie', film.film.ids.tmdb, near)
  const name = meta?.name ?? film.film.name ?? 'Untitled'
  return (
    <li ref={ref} className={styles.film} style={{ '--i': index } as CSSProperties}>
      <span className={styles.filmDate}>
        {new Date(film.watched_at).toLocaleDateString('en-GB', {
          day: 'numeric',
          month: 'short',
          ...(film.precision === 'day' ? { timeZone: 'UTC' } : {}),
        })}
      </span>
      <TitleLink type="movie" slug={film.film.slug} className={styles.filmName}>
        {name}
      </TitleLink>
      <span className={styles.filmYear}>{film.film.year ?? ''}</span>
      <span>{film.again ? <span className={styles.again}>Again</span> : null}</span>
    </li>
  )
}

function LeadAll({ y }: { y: Summary }) {
  const w = useContext(Who)
  if (y.plays === 0) {
    return (
      <p className={styles.lead}>
        Nothing played yet.
        {w === you && ' Everything your apps log, and anything you import, adds up here.'}
      </p>
    )
  }
  const hours = Math.round(y.minutes / 60)
  const years = y.by_year.length
  return (
    <p className={styles.lead}>
      Altogether {w.theyve} watched{' '}
      {timed(y) && (
        <>
          about{' '}
          <strong>
            <Marked>{hours >= 2 ? <CountUp to={hours} /> : duration(y.minutes)}</Marked>
            {hours >= 2 && ' hours'}
          </strong>
          :{' '}
        </>
      )}
      {both(y.episodes > 0 && plural(y.episodes, 'episode'), y.films > 0 && plural(y.films, 'film'))}
      {years > 1 ? `, across ${years} years` : ''}.
      {y.episodes > 0 && y.shows.length > 0 && ` Those episodes come from ${plural(y.shows.length, 'show')}.`}
      {y.rewatched > 0 && ` ${w.They} went back to ${plural(y.rewatched, 'thing')} ${w.theyd} seen before.`}
    </p>
  )
}

function ByYear({ y, username }: { y: Summary; username: string }) {
  const by = timed(y) ? (t: { minutes: number }) => t.minutes : (t: { plays: number }) => t.plays
  const most = Math.max(1, ...y.by_year.map(by))
  return (
    <ol className={styles.top}>
      {[...y.by_year].reverse().map((t, i) => (
        <li key={t.year} className={styles.topRow} style={{ '--i': i, '--share': by(t) / most } as CSSProperties}>
          <span className={styles.rank} />
          <span className={styles.topMain}>
            <Link to="/@{$username}/$year" params={{ username, year: String(t.year) }} className={styles.topName}>
              {t.year}
            </Link>
            <span className={styles.bar} aria-hidden="true" />
          </span>
          <span className={styles.topNum}>
            {timed(y) && t.minutes > 0 ? duration(t.minutes) : plural(t.plays, 'play')}
          </span>
        </li>
      ))}
    </ol>
  )
}

const one = (name: (codes: string[]) => string | undefined) => (s: Slice) => name([s.key]) ?? s.key

function Breakdowns({ y }: { y: Summary }) {
  const pairs: [string, Slice[], (s: Slice) => string][][] = [
    [
      ['Genres', y.genres, one(genres)],
      ['Decades', y.decades, (s) => s.key],
    ],
    [
      ['Countries', y.countries, one(countries)],
      ['Languages', y.languages, one(languages)],
    ],
    [
      ['Networks and services', y.networks, (s) => s.name ?? s.key],
      ['Studios', y.studios, (s) => s.name ?? s.key],
    ],
  ]
  return pairs.map((pair) => {
    const shown = pair.filter(([, slices]) => slices.length > 0)
    if (shown.length === 0) return null
    return (
      <div key={pair[0][0]} className={styles.columns}>
        {shown.map(([title, slices, name]) => (
          <Section key={title} title={title}>
            <Ranked y={y} slices={slices} name={name} />
          </Section>
        ))}
      </div>
    )
  })
}

const rankedSize = 8

function Ranked({ y, slices, name }: { y: Summary; slices: Slice[]; name: (s: Slice) => string }) {
  const pick = useContext(Pick)
  const [open, setOpen] = useState(false)
  const by = timed(y) ? (s: Slice) => s.minutes : (s: Slice) => s.plays
  const most = Math.max(1, ...slices.map(by))
  const shown = open ? slices : slices.slice(0, rankedSize)
  return (
    <>
      <ol className={styles.top}>
        {shown.map((s, i) => (
          <li key={s.key} className={styles.topRow} style={{ '--i': i, '--share': by(s) / most } as CSSProperties}>
            <span className={styles.rank}>{i + 1}</span>
            <span className={styles.topMain}>
              <button
                type="button"
                className={`${styles.topName} ${styles.rowButton}`}
                onClick={() => pick({ title: name(s), ids: s.titles })}
              >
                {name(s)}
              </button>
              <span className={styles.bar} aria-hidden="true" />
            </span>
            <span className={styles.topNum}>
              {timed(y) && s.minutes > 0 ? duration(s.minutes) : plural(s.plays, 'play')}
            </span>
          </li>
        ))}
      </ol>
      {slices.length > rankedSize && (
        <button type="button" className={styles.moreButton} onClick={() => setOpen(!open)}>
          {open ? 'Show fewer' : `Show all ${slices.length}`}
        </button>
      )}
    </>
  )
}

function tilesOf(y: Summary) {
  const tiles = new Map<number, Tile>()
  for (const s of y.shows) {
    if (s.show.ids.tethr)
      tiles.set(s.show.ids.tethr, { title: s.show, kind: 'show', note: plural(s.episodes, 'episode') })
  }
  const films = new Map<number, number>()
  for (const f of y.film_plays) {
    const id = f.film.ids.tethr
    if (!id) continue
    films.set(id, (films.get(id) ?? 0) + 1)
    tiles.set(id, { title: f.film, kind: 'movie', note: '' })
  }
  for (const [id, n] of films) {
    const tile = tiles.get(id)
    if (tile) tile.note = n > 1 ? `Film, seen ${n} times` : 'Film'
  }
  return tiles
}

function PickedSlip({
  y,
  picked,
  when,
  onClose,
}: {
  y: Summary
  picked: Picked | null
  when: string
  onClose: () => void
}) {
  const [last, setLast] = useState(picked)
  if (picked && picked !== last) setLast(picked)
  const shown = picked ?? last
  const tiles = tilesOf(y)
  const list = (shown?.ids ?? []).flatMap((id) => tiles.get(id) ?? [])
  return (
    <Slip
      open={picked !== null}
      onClose={onClose}
      title={shown ? (shown.day ? shown.title : `${shown.title}, ${when}`) : ''}
    >
      <SlipBody>
        <p className={styles.small}>{plural(list.length, 'title')}</p>
        <ul className={styles.pickList}>
          {list.map((t) => (
            <PickRow key={t.title.ids.tethr} tile={shown?.day ? { ...t, note: '' } : t} onPick={onClose} />
          ))}
        </ul>
      </SlipBody>
    </Slip>
  )
}

function PickRow({ tile, onPick }: { tile: Tile; onPick: () => void }) {
  const [ref, near] = useNear<HTMLLIElement>()
  const meta = useDetails(tile.kind, tile.title.ids.tmdb, near)
  const id = tile.title.ids.tethr ?? 0
  const name = meta?.name ?? tile.title.name ?? 'Untitled'
  return (
    <li ref={ref}>
      <TitleLink type={tile.kind} slug={tile.title.slug} className={styles.pickRow} onClick={onPick}>
        <span className={styles.pickCover}>
          <Cover id={id} name={name} poster={meta?.poster} />
        </span>
        <span className={styles.pickText}>
          <span className={styles.pickName}>{name}</span>
          <span className={styles.faint}>{tile.note}</span>
        </span>
      </TitleLink>
    </li>
  )
}
