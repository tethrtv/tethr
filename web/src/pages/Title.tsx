import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useCanGoBack, useNavigate, useRouter } from '@tanstack/react-router'
import { Fragment, type ReactNode, useEffect, useState } from 'react'
import { api, problemMessage } from '../api/client'
import type { components } from '../api/schema'
import { Button } from '../components/Button'
import { Cover } from '../components/Cover'
import { useWatching } from '../components/Shell'
import { Slip, SlipBody, SlipFoot } from '../components/Slip'
import { Stars } from '../components/Stars'
import { useToast } from '../components/Toast'
import { useLogWatch } from '../components/WatchDate'
import { countries, elsewhere, genres, languages, runYears, types } from '../facts'
import { date, duration, ep, playedAgo, playedOn, plural } from '../format'
import { copyNoun, seasonsLine } from '../library'
import { type Details, type Group, type Season, useDetails, useGroup, useOrders, useSeason } from '../tmdb'
import lists from './Lists.module.css'
import { CopySlip } from './library/CopySlip'
import { alreadyOwned, loaded } from './library/shared'
import { ownerName, privacyWords } from './MyLists'
import { type NewListStep, NewListSteps, newListHeading } from './NewList'
import type { RuleSearch } from './RuleList'
import styles from './Title.module.css'
import { SomethingWrong } from './TitleReport'

type Detail = components['schemas']['TitleDetail']
type EpisodeDetail = components['schemas']['EpisodeDetail']
type SeasonDetail = components['schemas']['SeasonDetail']
type Play = components['schemas']['Play']
type ItemRef = components['schemas']['ItemRef']
type OwnRating = components['schemas']['TitleRating']

type Kind = 'movie' | 'show'

const today = () => new Date().toISOString().slice(0, 10)
const titleRef = (d: Detail): ItemRef => ({
  type: d.type,
  ids: d.title.ids.tethr ? { tethr: d.title.ids.tethr } : { tmdb: d.title.ids.tmdb },
})
const episodeRef = (show: Detail, e: EpisodeDetail): ItemRef =>
  e.episode.ids.tethr
    ? { type: 'episode', ids: { tethr: e.episode.ids.tethr } }
    : { type: 'episode', show: { tmdb: show.title.ids.tmdb }, season: e.episode.season, number: e.episode.number }
const shown = (e: EpisodeDetail) => e.episode.order ?? e.episode
const coverID = (d: Detail) => d.title.ids.tethr ?? d.title.ids.tmdb ?? 0
const aired = (e: EpisodeDetail) =>
  e.watches.length > 0 || (!!e.episode.first_aired && e.episode.first_aired <= today())
const how = (p: Play) =>
  p.action === 'scrobble' ? 'Played in an app' : p.action === 'checkin' ? 'Checked in' : 'Added by hand'
const names = (list?: string[]) => (list?.length ? new Intl.ListFormat('en-GB').format(list) : undefined)
const day = (iso: string) =>
  new Date(iso).toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' })
function rated(meta?: Details | null) {
  const c = meta?.certificate
  return c && (c.country === 'GB' ? c.rating : `${c.rating} (${c.country})`)
}

export function TitlePage({ slug, kind }: { slug: string; kind: Kind }) {
  const { profile } = useWatching()
  const navigate = useNavigate()
  const tmdb = Number(/^tmdb-(\d+)$/.exec(slug)?.[1]) || undefined
  const title = useQuery({
    queryKey: ['title', profile.id, kind, slug],
    queryFn: async () => {
      const { data, response } = await api.GET('/v1/titles/{id}', {
        params: { path: { id: slug }, query: { profile_id: profile.id, type: kind } },
      })
      if (response.status === 404) return null
      if (!data) throw new Error('could not load the title')
      return data
    },
  })
  const unseen = useDetails(kind, title.data === null ? tmdb : undefined)
  const d: Detail | undefined =
    title.data ?? (unseen ? { type: kind, title: { ids: { tmdb } }, watches: [] } : undefined)
  const wanted = d?.title.slug

  useEffect(() => {
    if (!d || !wanted || wanted === slug || (tmdb && wanted.startsWith('t-'))) return
    navigate({ to: d.type === 'movie' ? '/films/$slug' : '/shows/$slug', params: { slug: wanted }, replace: true })
  }, [d, wanted, slug, tmdb, navigate])

  if (title.data === null && (!tmdb || unseen === null)) {
    return (
      <div className={lists.page}>
        <Back />
        <header className={lists.head}>
          <h1 className={lists.title}>Not found</h1>
          <p className={lists.lead}>There’s no film or show here. It may have been merged into another one.</p>
        </header>
      </div>
    )
  }
  if (!d) return null
  return d.type === 'show' ? <Show detail={d} profileID={profile.id} /> : <Film detail={d} profileID={profile.id} />
}

function Back() {
  const router = useRouter()
  if (!useCanGoBack()) {
    return (
      <Link to="/" className={`${lists.textButton} ${styles.back}`}>
        Today
      </Link>
    )
  }
  return (
    <button type="button" className={`${lists.textButton} ${styles.back}`} onClick={() => router.history.back()}>
      Back
    </button>
  )
}

function useRefresh(profileID: number) {
  const queries = useQueryClient()
  return () => {
    for (const key of ['title', 'history', 'up-next', 'upcoming', 'playback', 'watchlist', 'lists']) {
      queries.invalidateQueries({ queryKey: [key, profileID] })
    }
    queries.invalidateQueries({ queryKey: ['list'] })
  }
}

const clearing = new Set<number>()

function RateIt({
  item,
  rating,
  label,
  name,
  profileID,
  small,
}: {
  item: ItemRef
  rating?: OwnRating
  label: string
  name: string
  profileID: number
  small?: boolean
}) {
  const refresh = useRefresh(profileID)
  const toast = useToast()
  const [, redraw] = useState(0)
  const params = { query: { profile_id: profileID } }
  const rate = useMutation({
    mutationFn: async (n: number) => {
      const { data, error } = await api.POST('/v1/ratings', { params, body: { items: [{ item, rating: n }] } })
      if (error) throw error
      if (data.not_found?.length) throw new Error('Tethr couldn’t find that to rate it. Try again in a moment.')
    },
    onSettled: refresh,
  })
  const cleared = !!rating && clearing.has(rating.id)
  const value = rate.isPending ? rate.variables : cleared ? undefined : rating?.rating

  const change = (n: number | null) => {
    if (n !== null) {
      if (rating) clearing.delete(rating.id)
      rate.mutate(n)
      return
    }
    if (!rating) return
    const id = rating.id
    clearing.add(id)
    redraw((r) => r + 1)
    toast({
      text: `Took your rating off ${name}.`,
      commit: () => {
        if (!clearing.has(id)) return undefined
        return api
          .DELETE('/v1/ratings/{id}', { params: { ...params, path: { id } } })
          .then(({ error }) => {
            if (error) throw error
          })
          .finally(() => {
            clearing.delete(id)
            refresh()
          })
      },
      undo: () => {
        clearing.delete(id)
        redraw((r) => r + 1)
      },
    })
  }

  return (
    <>
      <Stars value={value} label={label} onChange={change} small={small} disabled={rate.isPending} />
      {rate.isError && <span className={lists.error}>{problemMessage(rate.error)}</span>}
    </>
  )
}

function useLog(profileID: number) {
  return useLogWatch(profileID, useRefresh(profileID))
}

function useUnlog(profileID: number) {
  const refresh = useRefresh(profileID)
  return useMutation({
    mutationFn: async (plays: Play[]) => {
      for (const p of plays) {
        const { error } = await api.DELETE('/v1/history/{id}', {
          params: { path: { id: p.id }, query: { profile_id: profileID } },
        })
        if (error) throw error
      }
    },
    onSuccess: refresh,
  })
}

function ruleLinks(items: { name: string; search: RuleSearch }[], join: 'and' | 'comma' = 'and'): ReactNode {
  if (!items.length) return undefined
  const link = (i: { name: string; search: RuleSearch }, n: number) => (
    <Link
      to="/lists/rule"
      search={i.search}
      className={styles.factLink}
      title="Start a list that fills itself from this"
    >
      {n === 0 ? i.name[0].toUpperCase() + i.name.slice(1) : i.name}
    </Link>
  )
  if (join === 'comma') {
    return items.map((i, n) => (
      <Fragment key={i.name}>
        {n > 0 && ', '}
        {link(i, n)}
      </Fragment>
    ))
  }
  let n = 0
  return new Intl.ListFormat('en-GB')
    .formatToParts(items.map((i) => i.name))
    .map((part) => (part.type === 'element' ? <Fragment key={part.value}>{link(items[n], n++)}</Fragment> : part.value))
}

const companyLinks = (list: { wikidata: string; name: string }[] | undefined, key: 'studio' | 'network') =>
  ruleLinks((list ?? []).map((c) => ({ name: c.name, search: { [key]: c.wikidata } })))

const genreLinks = (kind: Kind, slugs?: string[]) =>
  ruleLinks(
    (slugs ?? []).map((g) => ({ name: genres([g])?.toLowerCase() ?? g, search: { kind, genre: g } })),
    'comma',
  )

const typeLinks = (kind: Kind, flags?: string[]) =>
  ruleLinks(
    (flags ?? [])
      .filter((f) => !(f === 'animated' && flags?.includes('anime')))
      .map((f) => ({ name: types(kind, [f])?.toLowerCase() ?? f, search: { kind, type: f } })),
    'comma',
  )

function Facts({ facts }: { facts: [string, ReactNode][] }) {
  const shown = facts.filter((f) => !!f[1] && !(Array.isArray(f[1]) && f[1].length === 0))
  if (!shown.length) return null
  return (
    <dl className={styles.facts}>
      {shown.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  )
}

function Elsewhere({ detail: d }: { detail: Detail }) {
  const links = elsewhere(d.type, d.title.ids)
  if (!links.length) return null
  return (
    <p className={styles.elsewhere}>
      <span>Elsewhere</span>{' '}
      {links.map((l, i) => (
        <Fragment key={l.name}>
          {i > 0 && ', '}
          <a href={l.url} target="_blank" rel="noopener noreferrer">
            {l.name}
          </a>
        </Fragment>
      ))}
    </p>
  )
}

function About({ meta, made }: { meta?: Details | null; made: string }) {
  const by = names(meta?.creators)
  const cast = names(meta?.cast)
  if (!meta || (!meta.overview && !by && !cast)) return null
  return (
    <div className={styles.about}>
      {meta.tagline && <p className={styles.tagline}>{meta.tagline}</p>}
      {meta.overview && <p className={styles.overview}>{meta.overview}</p>}
      {(by || cast) && (
        <p className={styles.credits}>
          {by && `${made} ${by}. `}
          {cast && `With ${cast}.`}
        </p>
      )}
    </div>
  )
}

function Show({ detail: d, profileID }: { detail: Detail; profileID: number }) {
  const meta = useDetails('show', d.title.ids.tmdb)
  const group = useGroup(d.title.ids.tmdb, d.episode_order)
  const name = meta?.name ?? d.title.name ?? 'Untitled show'
  const since = d.rewatch_from ? Date.parse(d.rewatch_from) : 0
  const everyPlay = (d.seasons ?? []).filter((s) => s.number > 0).flatMap((s) => s.episodes.filter(aired))
  const finale = everyPlay[everyPlay.length - 1]
  const rewatched = !!since && !!finale?.watches.some((w) => Date.parse(w.watched_at) > since)
  const rewatching = !!since && !rewatched
  const seasons = (d.seasons ?? []).map((s) =>
    rewatching
      ? {
          ...s,
          episodes: s.episodes.map((e) => ({
            ...e,
            watches: e.watches.filter((w) => Date.parse(w.watched_at) > since),
          })),
        }
      : s,
  )
  const numbered = seasons.filter((s) => s.number > 0)
  const episodes = numbered.flatMap((s) => s.episodes)
  const out = episodes.filter(aired)
  const seen = out.filter((e) => e.watches.length).length
  const left = out.length - seen
  const before = everyPlay
    .filter((e) => rewatched && e.episode.first_aired && Date.parse(e.episode.first_aired) < since)
    .map((e) => e.watches.filter((w) => Date.parse(w.watched_at) <= since).length)
  const rounds = before.length
    ? Math.min(...before) + 1
    : everyPlay.length
      ? Math.min(...everyPlay.map((e) => e.watches.length))
      : 0
  const paused = episodes.find((e) => e.resume && !e.watches.length)
  const sizes = d.episode_order
    ? group?.seasons.map((s) => ({ number: s.number, episodes: s.episodes.length }))
    : meta?.seasons
  const counts = (sizes ?? []).filter((s) => s.episodes > 0)
  const listed = counts.filter((s) => s.number > 0)
  const total = listed.reduce((sum, s) => sum + s.episodes, 0)
  const outlined = !sizes || episodes.length >= total
  const numbers = [...new Set([...seasons.map((s) => s.number), ...counts.map((s) => s.number)])].sort(
    (a, b) => Number(a === 0) - Number(b === 0) || a - b,
  )
  const firstGap = numbered.find((s) => s.episodes.some((e) => aired(e) && !e.watches.length))
  const [chosen, setChosen] = useState<number>()
  const current =
    chosen ??
    firstGap?.number ??
    (outlined ? numbered[numbered.length - 1]?.number : undefined) ??
    numbers.find((n) => n > 0) ??
    numbers[0]
  const runtime = d.title.runtime_minutes ?? meta?.runtime
  const behind = numbered.some(
    (s) => current !== undefined && s.number < current && s.episodes.some((e) => aired(e) && !e.watches.length),
  )
  useOutline(profileID, !outlined && seen > 0)

  return (
    <div className={`${lists.page} ${styles.page}`}>
      <Back />
      <header className={styles.masthead}>
        <Cover id={coverID(d)} name={name} poster={meta?.poster} size="l" />
        <div className={styles.body}>
          <h1 className={lists.title}>{name}</h1>
          <About meta={meta} made="Created by" />
          <Facts
            facts={[
              ['Original title', d.title.original_name !== name ? d.title.original_name : undefined],
              ['Aired', runYears(d.facts?.started, d.facts?.ended, d.title.year ?? meta?.year)],
              [
                'Episodes',
                outlined && episodes.length
                  ? `${episodes.length} in ${plural(numbered.length, 'season')}`
                  : total
                    ? `${total} in ${plural(listed.length, 'season')}`
                    : undefined,
              ],
              ['Runtime', runtime ? `About ${duration(runtime)} each` : undefined],
              ['Network', companyLinks(d.facts?.networks, 'network') ?? names(meta?.networks)],
              ['Studio', companyLinks(d.facts?.studios, 'studio')],
              ['Genre', genreLinks('show', d.facts?.genres)],
              ['Type', typeLinks('show', d.facts?.type_flags)],
              ['Country', countries(d.facts?.countries)],
              ['Language', languages(d.facts?.languages)],
              ['Rated', rated(meta)],
            ]}
          />
          <Elsewhere detail={d} />
          <div className={styles.progress}>
            <p className={lists.lead}>
              {!outlined && seen ? (
                <>
                  You’ve seen <strong>{seen}</strong> so far. Tethr is fetching the rest of the episode list.
                </>
              ) : rewatching ? (
                <>
                  Rewatching since {date(d.rewatch_from ?? '')}. You’ve seen <strong>{seen}</strong> of {out.length}{' '}
                  again. {left} to go
                  {runtime ? `, about ${duration(left * runtime)}` : ''}.
                </>
              ) : !out.length ? (
                'You haven’t started this yet.'
              ) : !left ? (
                `You’ve seen every episode that’s aired.${rounds > 1 ? ` Watched ${rounds === 2 ? 'twice' : `${rounds} times`}.` : ''}`
              ) : (
                <>
                  You’ve seen <strong>{seen}</strong> of {out.length}. {left} to go
                  {runtime ? `, about ${duration(left * runtime)}` : ''}.
                </>
              )}
              {paused &&
                ` Paused in ${ep(shown(paused).season, shown(paused).number)}, ${Math.round(paused.resume?.progress ?? 0)}% in.`}
            </p>
            {outlined && !!numbered.length && (
              <div className={styles.tally} aria-hidden="true">
                {numbered.map((s) => (
                  <span key={s.number} className={styles.tallyGroup}>
                    {s.episodes.map((e) => (
                      <span
                        key={e.episode.ids.tethr}
                        className={`${styles.tick} ${e.watches.length ? styles.done : ''} ${aired(e) ? '' : styles.later}`}
                      />
                    ))}
                    <span className={`${lists.code} ${styles.tallyLabel}`}>S{s.number}</span>
                  </span>
                ))}
              </div>
            )}
          </div>
          {outlined && (rewatching || (out.length > 0 && !left)) && (
            <Rewatch show={d} rewatching={rewatching} profileID={profileID} />
          )}
          <Yours detail={d} name={name} profileID={profileID} />
        </div>
      </header>

      {current !== undefined && (
        <section className={styles.episodes}>
          <OrderPicker show={d} profileID={profileID} onPick={() => setChosen(undefined)} />
          <div className={lists.filters}>
            <span className={lists.faint}>Season</span>
            <fieldset className={lists.options}>
              <legend className={lists.hidden}>Season</legend>
              {numbers.map((n) => (
                <label key={n} className={n === current ? `${lists.option} ${lists.chosen}` : lists.option}>
                  <input type="radio" name="season" checked={n === current} onChange={() => setChosen(n)} />
                  {n ? n : 'Specials'}
                </label>
              ))}
            </fieldset>
          </div>
          <Episodes
            show={d}
            episodes={seasons.find((s) => s.number === current)?.episodes ?? []}
            detail={seasons.find((s) => s.number === current)}
            season={current}
            group={d.episode_order ? (group ?? undefined) : undefined}
            behind={behind}
            profileID={profileID}
          />
        </section>
      )}
      <SomethingWrong id={d.title.ids.tethr} kind="show" name={name} />
    </div>
  )
}

function Rewatch({ show, rewatching, profileID }: { show: Detail; rewatching: boolean; profileID: number }) {
  const refresh = useRefresh(profileID)
  const change = useMutation({
    mutationFn: async () => {
      const params = { path: { id: show.title.ids.tethr ?? 0 }, query: { profile_id: profileID } }
      const { error } = rewatching
        ? await api.DELETE('/v1/up-next/rewatch/{id}', { params })
        : await api.PUT('/v1/up-next/rewatch/{id}', { params })
      if (error) throw error
    },
    onSuccess: refresh,
  })
  return (
    <p className={styles.actions}>
      <Button
        variant={rewatching ? 'text' : 'plain'}
        onClick={() => change.mutate()}
        disabled={change.isPending || !show.title.ids.tethr}
      >
        {rewatching ? 'Stop rewatching' : 'Watch again'}
      </Button>
      {change.isError && <span className={lists.error}>{problemMessage(change.error)}</span>}
    </p>
  )
}

function Episodes({
  show,
  episodes,
  detail,
  season,
  group,
  behind,
  profileID,
}: {
  show: Detail
  episodes: EpisodeDetail[]
  detail?: SeasonDetail
  season: number
  group?: Group
  behind: boolean
  profileID: number
}) {
  const broadcast = useSeason(show.title.ids.tmdb, show.episode_order ? undefined : season)
  const part = group?.seasons.find((s) => s.number === season)
  const info = show.episode_order ? part && { overview: '', episodes: part.episodes } : broadcast
  const log = useLog(profileID)
  const rows = merge(episodes, info ?? undefined, season)
  const rest = rows.filter((e) => aired(e) && !e.watches.length)
  const seasonID = detail?.ids?.tethr
  const seasonName = season ? `season ${season}` : 'the specials'
  return (
    <>
      {seasonID && (
        <div className={`${styles.rating} ${styles.seasonRating}`}>
          <span className={lists.faint}>Your rating of {seasonName}</span>
          <RateIt
            key={seasonID}
            item={{ type: 'season', ids: { tethr: seasonID } }}
            rating={detail?.rating}
            label={`Your rating of ${seasonName}`}
            name={seasonName}
            profileID={profileID}
          />
        </div>
      )}
      {info?.overview && (
        <Synopsis
          text={info.overview}
          hidden={behind}
          reveal={`Read about ${season ? `season ${season}` : 'the specials'}`}
          className={styles.seasonBlurb}
        />
      )}
      <EpisodeTable show={show} episodes={rows} info={info ?? undefined} profileID={profileID} />
      {rest.length > 1 && (
        <p>
          <Button
            onClick={() =>
              log.mutate({
                items: rest.map((e) => episodeRef(show, e)),
                label: season ? `the rest of season ${season}` : 'the rest of the specials',
                released: rest.every((e) => e.episode.first_aired),
              })
            }
            disabled={log.isPending}
          >
            Tick off the rest of {season ? `season ${season}` : 'the specials'}
          </Button>
        </p>
      )}
      {log.isError && <p className={lists.error}>{problemMessage(log.error)}</p>}
    </>
  )
}

function merge(server: EpisodeDetail[], info: Season | undefined, season: number): EpisodeDetail[] {
  if (!info) return server
  const known = new Map(server.map((e) => [shown(e).number, e]))
  const rows = info.episodes.map((m): EpisodeDetail => {
    const first_aired = m.air_date ?? undefined
    const e = known.get(m.number)
    if (!e) {
      const order = m.aired && { season, number: m.number }
      return { episode: { ids: {}, ...(m.aired ?? { season, number: m.number }), order, first_aired }, watches: [] }
    }
    return e.episode.first_aired ? e : { ...e, episode: { ...e.episode, first_aired } }
  })
  const listed = new Set(info.episodes.map((m) => m.number))
  return [...rows, ...server.filter((e) => !listed.has(shown(e).number))].sort(
    (a, b) => shown(a).number - shown(b).number,
  )
}

function OrderPicker({ show, profileID, onPick }: { show: Detail; profileID: number; onPick: () => void }) {
  const orders = useOrders(show.title.ids.tmdb)
  const refresh = useRefresh(profileID)
  const pick = useMutation({
    mutationFn: async (group: string) => {
      const path = { id: String(show.title.ids.tethr) }
      const query = { profile_id: profileID }
      const { error } = group
        ? await api.PUT('/v1/titles/{id}/episode-order', { params: { path, query }, body: { tmdb_group: group } })
        : await api.DELETE('/v1/titles/{id}/episode-order', { params: { path, query } })
      if (error) throw error
    },
    onSuccess: () => {
      onPick()
      refresh()
    },
  })
  if (!orders?.length || !show.title.ids.tethr) return null
  const current = pick.isPending ? pick.variables : (show.episode_order ?? '')
  return (
    <div className={lists.filters}>
      <span className={lists.faint}>Order</span>
      <fieldset className={lists.options} disabled={pick.isPending}>
        <legend className={lists.hidden}>Episode order</legend>
        {[{ id: '', name: 'Aired' }, ...orders].map((o) => (
          <label key={o.id} className={o.id === current ? `${lists.option} ${lists.chosen}` : lists.option}>
            <input type="radio" name="order" checked={o.id === current} onChange={() => pick.mutate(o.id)} />
            {o.name}
          </label>
        ))}
      </fieldset>
      {pick.isError && <p className={lists.error}>{problemMessage(pick.error)}</p>}
    </div>
  )
}

function useOutline(profileID: number, waiting: boolean) {
  const queries = useQueryClient()
  useEffect(() => {
    if (!waiting) return
    let tries = 0
    const timer = setInterval(() => {
      if (++tries > 8) clearInterval(timer)
      queries.invalidateQueries({ queryKey: ['title', profileID] })
    }, 15000)
    return () => clearInterval(timer)
  }, [queries, profileID, waiting])
}

function Synopsis({
  text,
  hidden,
  reveal,
  className,
}: {
  text: string
  hidden: boolean
  reveal: string
  className?: string
}) {
  const [open, setOpen] = useState(false)
  const [shown, setShown] = useState(!hidden)
  if (!shown) {
    return (
      <button
        type="button"
        className={`${lists.textButton} ${styles.reveal} ${className ?? ''}`}
        onClick={() => {
          setShown(true)
          setOpen(true)
        }}
      >
        {reveal}
      </button>
    )
  }
  return (
    <button
      type="button"
      className={`${styles.synopsis} ${open ? styles.open : ''} ${className ?? ''}`}
      aria-expanded={open}
      onClick={() => setOpen(!open)}
    >
      {text}
    </button>
  )
}

function EpisodeTable({
  show,
  episodes,
  info,
  profileID,
}: {
  show: Detail
  episodes: EpisodeDetail[]
  info?: Season
  profileID: number
}) {
  return (
    <table className={styles.eps}>
      <thead>
        <tr className={lists.faint}>
          <th scope="col">
            <span className={lists.hidden}>Watched</span>
          </th>
          <th scope="col">No.</th>
          <th scope="col">Title</th>
          <th scope="col" className={styles.colAired}>
            Aired
          </th>
          <th scope="col" className={styles.colLog}>
            Logged
          </th>
        </tr>
      </thead>
      <tbody>
        {episodes.map((e) => (
          <Episode
            key={e.episode.ids.tethr ?? `n${shown(e).number}`}
            show={show}
            e={e}
            info={info?.episodes.find((n) => n.number === shown(e).number)}
            profileID={profileID}
          />
        ))}
      </tbody>
    </table>
  )
}

function Episode({
  show,
  e,
  info,
  profileID,
}: {
  show: Detail
  e: EpisodeDetail
  info?: Season['episodes'][number]
  profileID: number
}) {
  const log = useLog(profileID)
  const unlog = useUnlog(profileID)
  const toast = useToast()
  const plays = e.watches.map((w) => w.id).join()
  const [cleared, setCleared] = useState('')
  const seen = e.watches.length > 0 && cleared !== plays
  const due = !aired(e)
  const label = info?.name ?? `Episode ${shown(e).number}`
  const busy = log.isPending || unlog.isPending

  const toggle = () => {
    if (!seen) {
      log.mutate({ items: [episodeRef(show, e)], label, released: e.episode.first_aired })
      return
    }
    const n = e.watches.length
    setCleared(plays)
    toast({
      text: n > 1 ? `Took all ${n} plays of ${label} off your history.` : `Unticked ${label}.`,
      commit: () => unlog.mutateAsync(e.watches),
      undo: () => setCleared(''),
    })
  }

  return (
    <tr className={due ? styles.due : undefined}>
      <td className={styles.colTick}>
        <button
          type="button"
          aria-label={seen ? `Untick ${label}` : `Tick off ${label}`}
          aria-pressed={seen}
          className={seen || log.isPending ? `${lists.tickbox} ${lists.on}` : lists.tickbox}
          onClick={toggle}
          disabled={due || busy}
        >
          <svg viewBox="0 0 20 20" width="20" height="20" aria-hidden="true">
            <path
              d="M4.5 10.5l3.6 3.6L15.5 6"
              fill="none"
              stroke="currentColor"
              strokeWidth="2.4"
              strokeLinecap="round"
            />
          </svg>
        </button>
      </td>
      <td className={`${lists.code} ${styles.num}`}>{shown(e).number}</td>
      <td className={styles.colTitle}>
        <span className={styles.epName}>{label}</span>
        {info?.overview && <Synopsis text={info.overview} hidden={!seen} reveal="Read what happens" />}
        <span className={lists.small}>
          {[
            info?.runtime && duration(info.runtime),
            seen && e.watches.length > 1 && `Seen ${e.watches.length} times`,
            e.resume && !seen && `Paused at ${Math.round(e.resume.progress)}%`,
          ]
            .filter(Boolean)
            .join('. ')}
          {(log.error || unlog.error) && problemMessage(log.error ?? unlog.error)}
        </span>
        {seen && (
          <span className={styles.epRating}>
            <RateIt
              item={episodeRef(show, e)}
              rating={e.rating}
              label={`Your rating of ${label}`}
              name={label}
              profileID={profileID}
              small
            />
          </span>
        )}
      </td>
      <td className={`${lists.code} ${styles.colAired}`}>
        {e.episode.first_aired && (due ? `Due ${day(e.episode.first_aired)}` : date(e.episode.first_aired))}
      </td>
      <td className={`${lists.small} ${styles.colLog}`}>
        {seen && `${how(e.watches[0])}, ${playedAgo(e.watches[0])}`}
      </td>
    </tr>
  )
}

function Film({ detail: d, profileID }: { detail: Detail; profileID: number }) {
  const meta = useDetails('movie', d.title.ids.tmdb)
  const name = meta?.name ?? d.title.name ?? 'Untitled film'
  const log = useLog(profileID)
  const unlog = useUnlog(profileID)
  const plays = d.watches
  const self = titleRef(d)
  const runtime = d.title.runtime_minutes ?? meta?.runtime

  return (
    <div className={`${lists.page} ${styles.page}`}>
      <Back />
      <header className={styles.masthead}>
        <Cover id={coverID(d)} name={name} poster={meta?.poster} size="l" />
        <div className={styles.body}>
          <h1 className={lists.title}>{name}</h1>
          <About meta={meta} made="Directed by" />
          <Facts
            facts={[
              ['Original title', d.title.original_name !== name ? d.title.original_name : undefined],
              ['Released', d.title.released ? date(d.title.released) : (d.title.year ?? meta?.year)?.toString()],
              ['Runtime', runtime ? duration(runtime) : undefined],
              ['Studio', companyLinks(d.facts?.studios, 'studio')],
              ['Genre', genreLinks('movie', d.facts?.genres)],
              ['Type', typeLinks('movie', d.facts?.type_flags)],
              ['Country', countries(d.facts?.countries)],
              ['Language', languages(d.facts?.languages)],
              ['Rated', rated(meta)],
            ]}
          />
          <Elsewhere detail={d} />
          <div className={styles.progress}>
            <p className={lists.lead}>
              {d.resume
                ? `Paused ${Math.round(d.resume.progress)}% in${runtime ? `, with about ${duration(Math.round(runtime * (1 - d.resume.progress / 100)))} left` : ''}. Any connected app can pick it up.`
                : plays.length
                  ? `Watched ${plays.length === 1 ? 'once' : plural(plays.length, 'time')}${plays[0].precision === 'none' ? '' : `, last ${playedAgo(plays[0])}`}.`
                  : 'Not watched yet.'}
            </p>
            {d.resume && (
              <span className={lists.meter}>
                <span style={{ transform: `scaleX(${d.resume.progress / 100})` }} />
              </span>
            )}
          </div>
          <p className={styles.actions}>
            <Button
              variant={plays.length ? 'plain' : 'primary'}
              onClick={() => log.mutate({ items: [self], label: name, released: d.title.released })}
              disabled={log.isPending}
            >
              {plays.length ? 'Log another watch' : 'Tick off as watched'}
            </Button>
          </p>
          {log.isError && <p className={lists.error}>{problemMessage(log.error)}</p>}
          <Yours detail={d} name={name} profileID={profileID} />
        </div>
      </header>

      {!!plays.length && (
        <section>
          <h2 className={lists.sectionTitle}>Plays</h2>
          <ol className={lists.plainList}>
            {plays.map((p) => (
              <li key={p.id} className={styles.play}>
                <span className={lists.code}>{playedOn(p)}</span>
                <span className={lists.quiet}>{how(p)}</span>
                <button
                  type="button"
                  className={`${lists.textButton} ${lists.remove}`}
                  onClick={() => unlog.mutate([p])}
                  disabled={unlog.isPending}
                >
                  Remove
                </button>
              </li>
            ))}
          </ol>
        </section>
      )}
      <SomethingWrong id={d.title.ids.tethr} kind="movie" name={name} />
    </div>
  )
}

function Yours({ detail: d, name, profileID }: { detail: Detail; name: string; profileID: number }) {
  const refresh = useRefresh(profileID)
  const self = titleRef(d)
  const params = { query: { profile_id: profileID } }

  const list = useMutation({
    mutationFn: async () => {
      const { error } = d.listing
        ? await api.DELETE('/v1/watchlist/{id}', { params: { ...params, path: { id: d.listing.id } } })
        : await api.POST('/v1/watchlist', { params, body: { items: [{ item: self }] } })
      if (error) throw error
    },
    onSuccess: refresh,
  })
  const keepOff = useMutation({
    mutationFn: async () => {
      const path = { id: d.title.ids.tethr ?? 0 }
      const { error } = d.off_profile
        ? await api.DELETE('/v1/profile/hidden/{id}', { params: { ...params, path } })
        : await api.PUT('/v1/profile/hidden/{id}', { params: { ...params, path } })
      if (error) throw error
    },
    onSuccess: refresh,
  })

  return (
    <div className={styles.yours}>
      <div className={styles.rating}>
        <span className={lists.faint}>Your rating</span>
        <RateIt item={self} rating={d.rating} label={`Your rating of ${name}`} name={name} profileID={profileID} />
      </div>
      <p className={lists.small}>
        {d.listing ? (
          <>
            On your watchlist since {date(d.listing.listed_at)}.{' '}
            <button type="button" className={lists.textButton} onClick={() => list.mutate()} disabled={list.isPending}>
              Take it off
            </button>
          </>
        ) : (
          <button type="button" className={lists.textButton} onClick={() => list.mutate()} disabled={list.isPending}>
            Add to watchlist
          </button>
        )}
      </p>
      <OnShelves detail={d} name={name} profileID={profileID} />
      <OnLists detail={d} profileID={profileID} />
      <p className={lists.small}>
        {d.off_profile && <>Kept off your profile. </>}
        <button
          type="button"
          className={lists.textButton}
          onClick={() => keepOff.mutate()}
          disabled={keepOff.isPending}
        >
          {d.off_profile ? 'Let it show again' : 'Keep off my profile'}
        </button>
      </p>
      {list.isError && <p className={lists.error}>{problemMessage(list.error)}</p>}
      {keepOff.isError && <p className={lists.error}>{problemMessage(keepOff.error)}</p>}
    </div>
  )
}

function OnShelves({ detail: d, name, profileID }: { detail: Detail; name: string; profileID: number }) {
  const { profile } = useWatching()
  const queries = useQueryClient()
  const toast = useToast()
  const [adding, setAdding] = useState(false)
  const [what, setWhat] = useState(-1)
  const id = d.title.ids.tethr
  const owned = useQuery({
    queryKey: ['library', profileID, 'title', id],
    enabled: !!id,
    queryFn: () => loaded(api.GET('/v1/library', { params: { query: { profile_id: profileID, title_id: id } } })),
  })
  const entry = owned.data?.items[0]
  const seasons = (d.seasons ?? []).filter((s) => s.ids?.tethr)
  const canAdd = profile.kind !== 'kids' && profile.kind !== 'guest'
  if (owned.isError) return <p className={lists.error}>{problemMessage(owned.error)}</p>
  if (!id || owned.isPending || (!entry && !canAdd)) return null
  const copies = entry
    ? [...new Set(entry.copies.map((c) => (c.media_type === 'digital' ? `a ${copyNoun(c)}` : copyNoun(c))))]
    : []
  return (
    <div className={lists.small}>
      {entry ? (
        <>
          On your shelves: {new Intl.ListFormat('en-GB').format(copies)}
          {entry.item.type === 'show' && seasonsLine(entry) ? `. ${seasonsLine(entry)}` : ''}.{' '}
          <Link to="/library" className={lists.textButton}>
            Your library
          </Link>
        </>
      ) : null}
      {canAdd && (
        <>
          {entry && ' · '}
          <button type="button" className={lists.textButton} onClick={() => setAdding(true)}>
            {entry ? 'Add another copy' : 'Add to your library'}
          </button>
        </>
      )}
      <CopySlip
        open={adding}
        onClose={() => setAdding(false)}
        title={`Add ${name} to your library`}
        lead={
          d.type === 'show' && seasons.length > 0 ? (
            <fieldset className={lists.options}>
              <legend className={lists.faint}>What you have</legend>
              {[
                { number: -1, label: 'The whole show' },
                ...seasons.map((s) => ({ number: s.number, label: s.number ? `Season ${s.number}` : 'Specials' })),
              ].map((o) => (
                <label key={o.number} className={o.number === what ? `${lists.option} ${lists.chosen}` : lists.option}>
                  <input type="radio" name="what" checked={o.number === what} onChange={() => setWhat(o.number)} />
                  {o.label}
                </label>
              ))}
            </fieldset>
          ) : undefined
        }
        save={async (details) => {
          const season = what >= 0 ? seasons.find((s) => s.number === what)?.ids?.tethr : undefined
          const item = season ? { type: 'season' as const, ids: { tethr: season } } : titleRef(d)
          const { data, error } = await api.POST('/v1/library', {
            params: { query: { profile_id: profileID } },
            body: { items: [{ ...details, item }] },
          })
          if (error) throw error
          if (data.not_found.length)
            throw new Error('Tethr doesn’t know that title or season yet, so it can’t go on your shelves.')
          if (!data.added) toast({ text: alreadyOwned })
          queries.invalidateQueries({ queryKey: ['library'] })
        }}
      />
    </div>
  )
}

function OnLists({ detail: d, profileID }: { detail: Detail; profileID: number }) {
  const refresh = useRefresh(profileID)
  const [open, setOpen] = useState(false)
  const [step, setStep] = useState<'pick' | NewListStep>('pick')
  const [fresh, setFresh] = useState(0)
  const [said, setSaid] = useState('')
  const self = titleRef(d)
  const params = { query: { profile_id: profileID } }
  const on = new Map((d.lists ?? []).map((l) => [l.list_id, l.item_id]))
  const all = useQuery({
    queryKey: ['lists', profileID],
    enabled: open || on.size > 0,
    queryFn: async () => (await api.GET('/v1/lists', { params })).data ?? [],
  })
  const editable = all.data?.filter((l) => l.can_edit_items && !l.rule) ?? []
  const listed = all.data?.filter((l) => on.has(l.id)).map((l) => l.name) ?? []
  const byHand = editable.some((l) => on.has(l.id))

  const toggle = useMutation({
    mutationFn: async (l: { id: number; name: string }) => {
      const item = on.get(l.id)
      const { error } = item
        ? await api.DELETE('/v1/lists/{id}/items/{item}', { params: { ...params, path: { id: l.id, item } } })
        : await api.POST('/v1/lists/{id}/items', {
            params: { ...params, path: { id: l.id } },
            body: { items: [{ item: self }] },
          })
      if (error) throw error
      return item ? `Taken off ${l.name}.` : `Added to ${l.name}.`
    },
    onSuccess: (words) => {
      setSaid(words)
      refresh()
    },
  })
  const start = () => {
    setSaid('')
    toggle.reset()
    setStep('pick')
    setOpen(true)
  }
  const newList = () => {
    setSaid('')
    toggle.reset()
    setFresh((n) => n + 1)
    setStep('kind')
  }

  return (
    <div className={styles.onLists}>
      <p className={lists.small}>
        {listed.length > 0 && <>On {names(listed)}. </>}
        <button type="button" className={lists.textButton} onClick={start}>
          {byHand ? 'Change lists' : 'Add to a list'}
        </button>
      </p>
      <Slip
        open={open}
        onClose={() => setOpen(false)}
        step={step}
        title={step === 'pick' ? `Add ${d.title.name ?? 'this'} to a list` : newListHeading(step)}
      >
        {step === 'pick' ? (
          <>
            <SlipBody>
              {editable.length > 0 ? (
                <ul className={styles.pick}>
                  {editable.map((l) => (
                    <li key={l.id}>
                      <label className={styles.pickRow}>
                        <input
                          type="checkbox"
                          checked={on.has(l.id)}
                          disabled={toggle.isPending}
                          onChange={() => toggle.mutate(l)}
                        />
                        <span className={on.has(l.id) ? `${lists.tickbox} ${lists.on}` : lists.tickbox}>
                          <svg viewBox="0 0 20 20" width="20" height="20" aria-hidden="true">
                            <path
                              d="M4.5 10.5l3.6 3.6L15.5 6"
                              fill="none"
                              stroke="currentColor"
                              strokeWidth="2.4"
                              strokeLinecap="round"
                            />
                          </svg>
                        </span>
                        <span>
                          <span className={styles.pickName}>{l.name}</span>
                          <span className={styles.pickWho}>
                            {l.access === 'mine'
                              ? privacyWords[l.privacy]
                              : `${ownerName(l)}’s, ${privacyWords[l.privacy].toLowerCase()}`}
                          </span>
                        </span>
                        <span className={`${lists.code} ${styles.pickWho}`}>{l.item_count}</span>
                      </label>
                    </li>
                  ))}
                </ul>
              ) : (
                all.data && <p className={lists.quiet}>You haven’t made any lists yet.</p>
              )}
              <p className={styles.said} aria-live="polite">
                {toggle.isError ? <span className={lists.error}>{problemMessage(toggle.error)}</span> : said}
              </p>
              <p>
                <Button onClick={newList}>New list</Button>
              </p>
            </SlipBody>
            <SlipFoot>
              <Button variant="primary" onClick={() => setOpen(false)}>
                Done
              </Button>
              <span className={lists.quiet}>Ticking adds it straight away.</span>
            </SlipFoot>
          </>
        ) : (
          <NewListSteps
            key={fresh}
            step={step}
            onStep={setStep}
            title={{ ref: self, name: d.title.name ?? 'this', type: d.type, facts: d.facts }}
            onCancel={() => setStep('pick')}
            onMade={(l) => {
              setSaid(`Made ${l.name} and added this to it.`)
              refresh()
              setStep('pick')
            }}
          />
        )}
      </Slip>
    </div>
  )
}
