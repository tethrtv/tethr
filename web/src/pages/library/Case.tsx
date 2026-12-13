import { useMutation, useQuery } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { api, problemMessage } from '../../api/client'
import { Button } from '../../components/Button'
import { Cover } from '../../components/Cover'
import { Field } from '../../components/Field'
import { Slip, SlipBody, SlipFoot } from '../../components/Slip'
import { Rated } from '../../components/Stars'
import { TitleLink } from '../../components/TitleLink'
import { useToast } from '../../components/Toast'
import { ago, date, ep, plural } from '../../format'
import {
  band,
  bestCopy,
  type Copy,
  type CopyDetails,
  caseOf,
  copyNoun,
  type Entry,
  formatName,
  mainCopy,
  played,
  seasonsLine,
  spineInk,
  stickers,
  striped,
  watchedWords,
} from '../../library'
import { useNear } from '../../near'
import { useDetails } from '../../tmdb'
import styles from '../Library.module.css'
import lists from '../Lists.module.css'
import { CopySlip } from './CopySlip'
import { type Detail, loaded, useInView, useRefreshLibrary } from './shared'

export function Spine({ entry: e, picked, onPick }: { entry: Entry; picked: boolean; onPick: () => void }) {
  const ref = useInView<HTMLButtonElement>(picked)
  const main = mainCopy(e.copies)
  const also = e.copies.find((c) => caseOf(c) === 'digital' && caseOf(main) !== 'digital')
  const lent = e.copies.find((c) => c.lent_to)
  const loud = stickers(main).find((s) => s.loud)
  const name = e.item.title.name ?? 'Untitled'
  const gaps = (e.seasons ?? []).filter(
    (s) => s.number > 0 && !s.whole && s.have === 0 && e.copies.every((c) => c.season !== undefined),
  )
  const c = caseOf(main)
  return (
    <>
      <button
        ref={ref}
        type="button"
        className={[
          styles.spine,
          styles[c],
          e.item.type === 'show' && styles.show,
          picked && styles.picked,
          lent && !also && styles.lent,
        ]
          .filter(Boolean)
          .join(' ')}
        style={lent && !also ? undefined : c === 'digital' ? undefined : { background: ink(e) }}
        aria-label={`${name}, ${copyNoun(main)}${lent ? `, lent to ${lent.lent_to}` : ''}`}
        aria-expanded={picked}
        onClick={onPick}
      >
        {lent && !also && (
          <span className={styles.out}>
            OUT<small>{lent.lent_to}</small>
          </span>
        )}
        <span className={styles.band}>{band(main)}</span>
        {also && <span className={`${styles.band} ${styles.also}`}>FILE</span>}
        {striped(e.item.title.year) && <span className={styles.stripe} />}
        <span className={styles.spineTitle}>{name}</span>
        {e.item.title.year && <span className={styles.spineYear}>{String(e.item.title.year).slice(2)}</span>}
        {loud && c !== 'tape' && <span className={styles.gun}>{loud.text}</span>}
      </button>
      {gaps.map((s) => (
        <span key={s.number} className={styles.gap} title={`Season ${s.number} isn’t on your shelves`}>
          <b>S{s.number}</b>
        </span>
      ))}
    </>
  )
}

export const ink = (e: Entry) => spineInk(e.item.title.ids.tethr ?? 0, e.genres)

export function Poster({ entry: e, size = 'l' }: { entry: Entry; size?: 'l' }) {
  const [ref, near] = useNear<HTMLSpanElement>()
  const meta = useDetails(e.item.type === 'movie' ? 'movie' : 'show', e.item.title.ids.tmdb, near)
  return (
    <span ref={ref} className={styles.poster}>
      <Cover
        id={e.item.title.ids.tethr ?? 0}
        name={e.item.title.name ?? meta?.name}
        poster={meta?.poster}
        size={size}
        className={styles.fill}
      />
    </span>
  )
}

export function CaseHead({ copy, long }: { copy: Copy; long?: boolean }) {
  const c = caseOf(copy)
  const cls = c === 'bluray' || c === 'tape' ? styles.headLight : c === 'digital' ? styles.headDigital : ''
  return <div className={`${styles.caseHead} ${cls}`}>{(long ? formatName(copy) : band(copy)).toUpperCase()}</div>
}

export function Stickers({ copy }: { copy: CopyDetails }) {
  const loud = stickers(copy).filter((s) => s.loud)
  if (!loud.length) return null
  return (
    <span className={styles.stickers}>
      {loud.map((s) => (
        <span key={s.text} className={styles.sticker}>
          {s.text}
        </span>
      ))}
    </span>
  )
}

export function FaceOut({ entry: e, picked, onPick }: { entry: Entry; picked: boolean; onPick: () => void }) {
  const ref = useInView<HTMLButtonElement>(picked)
  const main = mainCopy(e.copies)
  return (
    <button
      ref={ref}
      type="button"
      className={picked ? `${styles.case} ${styles.caseOut}` : styles.case}
      aria-expanded={picked}
      onClick={onPick}
    >
      <CaseHead copy={main} />
      <span
        className={`${styles.caseFace} ${caseOf(main) === 'digital' ? styles.digitalFace : ''}`}
        style={{ width: 128, height: 180 }}
      >
        <Poster entry={e} />
        {e.paused !== undefined && (
          <span className={styles.rewind}>
            <i style={{ width: `${e.paused}%` }} />
          </span>
        )}
      </span>
      <Stickers copy={main} />
      <span className={styles.caseLabel}>{e.item.title.name}</span>
      <span className={styles.caseMeta}>
        {[e.item.title.year, e.paused !== undefined ? `stopped at ${Math.round(e.paused)}%` : seasonsLine(e)]
          .filter(Boolean)
          .join(' · ')}
      </span>
    </button>
  )
}

export function Counter({
  entry: shown,
  profileID,
  clerk,
  onAgain,
}: {
  entry: Entry
  profileID: number
  clerk?: boolean
  onAgain?: () => void
}) {
  const fresh = useQuery({
    queryKey: ['library', profileID, 'title', shown.item.title.ids.tethr],
    queryFn: () =>
      loaded(
        api.GET('/v1/library', {
          params: { query: { profile_id: profileID, title_id: shown.item.title.ids.tethr } },
        }),
      ),
  })
  const detail = useQuery({
    queryKey: ['library', profileID, 'detail', shown.item.title.ids.tethr],
    enabled: !!shown.item.title.ids.tethr,
    queryFn: () =>
      loaded(
        api.GET('/v1/library/titles/{id}', {
          params: { query: { profile_id: profileID }, path: { id: shown.item.title.ids.tethr ?? 0 } },
        }),
      ),
  })
  const e = fresh.data?.items[0] ?? shown
  if (fresh.data && !fresh.data.items.length) return null
  const main = mainCopy(e.copies)
  return (
    <div className={`${styles.counter} ${styles.opening}`}>
      <div className={styles.face}>
        <CaseHead copy={main} long />
        <span className={styles.caseFace} style={{ display: 'block', width: 160, height: 232 }}>
          <Poster entry={e} />
        </span>
        <Stickers copy={main} />
      </div>
      <div className={styles.about}>
        {clerk && (
          <p className={styles.clerk}>
            Picked for you from the Unwatched corner.{' '}
            <button type="button" className={lists.textButton} onClick={onAgain}>
              Another
            </button>
          </p>
        )}
        <h2>
          <TitleLink type={e.item.type} slug={e.item.title.slug}>
            {e.item.title.name ?? 'Untitled'}
          </TitleLink>
        </h2>
        <dl className={styles.facts}>
          {e.item.title.year && (
            <>
              <dt>Year</dt>
              <dd className={lists.code}>{e.item.title.year}</dd>
            </>
          )}
          {e.item.type === 'show' && seasonsLine(e) && (
            <>
              <dt>You own</dt>
              <dd>{seasonsLine(e)}</dd>
            </>
          )}
          <Story entry={e} detail={detail.data} />
          <dt>{e.copies.length === 1 ? 'Copy' : 'Copies'}</dt>
          <dd>
            <ul className={styles.copies}>
              {e.copies.map((c) => (
                <CopyRow key={c.id} copy={c} name={e.item.title.name ?? 'it'} profileID={profileID} />
              ))}
            </ul>
            {bestCopy(e.copies) && (
              <p className={styles.note}>Your best copy is the {copyNoun(bestCopy(e.copies) as Copy)}.</p>
            )}
          </dd>
        </dl>
        <p>
          <TitleLink type={e.item.type} slug={e.item.title.slug} className={lists.textButton}>
            Open {e.item.type === 'show' ? 'the show' : 'the film'}
          </TitleLink>
        </p>
      </div>
    </div>
  )
}

export function Story({ entry: e, detail: d }: { entry: Entry; detail?: Detail }) {
  if (!d) {
    return (
      <>
        <dt>Played</dt>
        <dd>{played(e)}</dd>
      </>
    )
  }
  const others = d.household.filter((m) => !m.you)
  const owned = Math.max(0, ...(e.seasons ?? []).filter((s) => s.whole || s.have > 0).map((s) => s.number))
  const everything = e.copies.some((c) => c.season === undefined && c.episode === undefined)
  const show = d.show
  const lists = [d.watchlist && 'your watchlist', ...d.lists.map((l) => l.name)].filter(Boolean) as string[]
  return (
    <>
      <dt>You</dt>
      <dd>
        {show
          ? d.last_watched_at
            ? `last watched ${ago(d.last_watched_at)}`
            : e.plays || e.paused !== undefined
              ? 'started'
              : 'not started'
          : watchedWords({ plays: e.plays, paused: e.paused })}
        {!show && d.last_watched_at && `, most recently ${ago(d.last_watched_at)}`}
        {d.last_app && ` in ${d.last_app}`}
        {e.rating ? (
          <>
            {' '}
            <Rated rating={e.rating} small />
          </>
        ) : null}
      </dd>
      {others.length > 0 && (
        <>
          <dt>The house</dt>
          <dd>
            <ul className={styles.copies}>
              {others.map((m) => (
                <li key={m.profile_id}>
                  {m.name}{' '}
                  {show
                    ? m.last_watched_at
                      ? `last watched ${ago(m.last_watched_at)}`
                      : m.plays
                        ? 'has started it'
                        : 'hasn’t started it'
                    : m.paused !== undefined
                      ? `stopped at ${Math.round(m.paused)}%`
                      : m.plays
                        ? `watched it ${m.plays === 1 ? 'once' : `${m.plays} times`}`
                        : 'hasn’t watched it'}
                  {!show && m.last_watched_at && `, most recently ${ago(m.last_watched_at)}`}
                  {m.rating ? (
                    <>
                      {' '}
                      <Rated rating={m.rating} small />
                    </>
                  ) : null}
                </li>
              ))}
            </ul>
          </dd>
        </>
      )}
      {show && show.aired > 0 && (
        <>
          <dt>Progress</dt>
          <dd>
            {show.watched === 0
              ? 'Not started'
              : show.next
                ? `You’re on ${ep(show.next.season, show.next.number)}`
                : show.watched >= show.aired
                  ? 'You’re up to date'
                  : 'You’ve seen the latest episode'}
            {`, ${show.watched} of ${plural(show.aired, 'episode')} watched`}
            {!everything && owned > 0 && show.latest_season > owned && (
              <span className={styles.note}>
                {show.latest_season === owned + 1
                  ? `Season ${show.latest_season} has aired and isn’t on your shelves.`
                  : `Seasons ${owned + 1} to ${show.latest_season} have aired and aren’t on your shelves.`}
              </span>
            )}
            {show.coming && (
              <span className={styles.note}>
                Season {show.coming.season}{' '}
                {show.coming.first_aired ? `starts ${date(show.coming.first_aired)}` : 'is on the way'}.
              </span>
            )}
          </dd>
        </>
      )}
      {lists.length > 0 && (
        <>
          <dt>On</dt>
          <dd>{new Intl.ListFormat('en-GB').format(lists)}</dd>
        </>
      )}
    </>
  )
}

export function CopyRow({ copy: c, name, profileID }: { copy: Copy; name: string; profileID: number }) {
  const refresh = useRefreshLibrary()
  const toast = useToast()
  const [lending, setLending] = useState(false)
  const [changing, setChanging] = useState(false)
  const [gone, setGone] = useState(false)
  const params = { query: { profile_id: profileID }, path: { id: c.id } }
  const back = useMutation({
    mutationFn: async () => {
      const { error } = await api.DELETE('/v1/library/copies/{id}/lent', { params })
      if (error) throw error
    },
    onSuccess: refresh,
  })
  if (gone) return null
  const which = [c.season !== undefined && `Season ${c.season}`, c.episode !== undefined && `episode ${c.episode}`]
    .filter(Boolean)
    .join(', ')
  const quality = stickers(c)
  const remove = () => {
    setGone(true)
    toast({
      text: `Took the ${copyNoun(c)} of ${name} off your shelves.`,
      commit: async () => {
        const { error } = await api.DELETE('/v1/library/copies/{id}', { params })
        if (error) throw error
        refresh()
      },
      undo: () => setGone(false),
    })
  }
  return (
    <li>
      <span>{which ? `${which}, ${copyNoun(c)}` : formatName(c)}</span>{' '}
      {quality.length > 0 && (
        <span className={styles.inlineStickers}>
          {quality.map((s) =>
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
      )}
      <span className={styles.copyActions}>
        <span className={lists.faint}>
          {c.lent_to ? `Lent to ${c.lent_to} ${ago(c.lent_at ?? c.added_at)}` : `Added ${ago(c.added_at)}`}
          {c.source === 'server'
            ? ' from your server'
            : c.source === 'app'
              ? ' by an app'
              : c.source === 'import'
                ? ' from an import'
                : ''}
        </span>
        {c.lent_to ? (
          <button type="button" className={lists.textButton} onClick={() => back.mutate()} disabled={back.isPending}>
            {c.lent_to} gave it back
          </button>
        ) : (
          c.source === 'hand' &&
          c.media_type !== 'digital' && (
            <button type="button" className={lists.textButton} onClick={() => setLending(true)}>
              Lend it to someone
            </button>
          )
        )}
        <button type="button" className={lists.textButton} onClick={() => setChanging(true)}>
          Change the copy
        </button>
        <button type="button" className={lists.textButton} onClick={remove}>
          Take it off your shelves
        </button>
      </span>
      {back.isError && <span className={lists.error}>{problemMessage(back.error)}</span>}
      <LendSlip open={lending} onClose={() => setLending(false)} copy={c} name={name} profileID={profileID} />
      <CopySlip
        open={changing}
        onClose={() => setChanging(false)}
        title={`Change the copy of ${name}`}
        initial={c}
        save={async (details) => {
          const { error } = await api.PUT('/v1/library/copies/{id}', { params, body: details })
          if (error) throw error
          refresh()
        }}
      />
    </li>
  )
}

export function LendSlip({
  open,
  onClose,
  copy,
  name,
  profileID,
}: {
  open: boolean
  onClose: () => void
  copy: Copy
  name: string
  profileID: number
}) {
  const refresh = useRefreshLibrary()
  const [to, setTo] = useState('')
  const was = useRef(open)
  const lend = useMutation({
    mutationFn: async () => {
      const { error } = await api.PUT('/v1/library/copies/{id}/lent', {
        params: { query: { profile_id: profileID }, path: { id: copy.id } },
        body: { to: to.trim() },
      })
      if (error) throw error
    },
    onSuccess: () => {
      refresh()
      onClose()
    },
  })
  const reset = lend.reset
  useEffect(() => {
    if (open && !was.current) {
      setTo('')
      reset()
    }
    was.current = open
  }, [open, reset])
  return (
    <Slip open={open} onClose={onClose} title={`Lend ${name}`}>
      <form
        onSubmit={(ev) => {
          ev.preventDefault()
          lend.mutate()
        }}
      >
        <SlipBody>
          <Field
            label="Who has it?"
            value={to}
            onChange={setTo}
            maxLength={60}
            autoFocus
            error={lend.isError ? problemMessage(lend.error) : undefined}
          />
        </SlipBody>
        <SlipFoot>
          <Button variant="primary" type="submit" disabled={!to.trim() || lend.isPending}>
            Lend it
          </Button>
          <Button variant="text" type="button" onClick={onClose}>
            Keep it here
          </Button>
        </SlipFoot>
      </form>
    </Slip>
  )
}
