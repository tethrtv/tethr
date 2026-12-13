import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { type ChangeEvent, useRef, useState } from 'react'
import { api, problemMessage } from '../api/client'
import type { components } from '../api/schema'
import { Button } from '../components/Button'
import { Field } from '../components/Field'
import { useWatching } from '../components/Shell'
import { Slip, SlipBody, SlipFoot } from '../components/Slip'
import { plural } from '../format'
import { type Film, type FilmList, isLetterboxd, readLetterboxd, unzip } from '../letterboxd'
import { hasHistory, isTVTime, readTVTime, tvtimeFile, unreadableOut } from '../tvtime'
import { ProfilePicker } from './connect'
import home from './Home.module.css'
import styles from './Import.module.css'
import listStyles from './Lists.module.css'
import { type Known, MatchFilms } from './MatchFilms'

type Import = components['schemas']['Import']
type ImportList = components['schemas']['ImportListSummary']

const parts = [
  ['history', 'Plays', 'play', 'plays'],
  ['watchlist', 'Watchlist', 'watchlist entry', 'watchlist entries'],
  ['playback', 'Resume points', 'resume point', 'resume points'],
  ['ratings', 'Ratings', 'rating', 'ratings'],
  ['hidden', 'Hidden shows', 'hidden show', 'hidden shows'],
  ['collection', 'Library copies', 'library copy', 'library copies'],
  ['list_entries', 'List entries', 'list entry', 'list entries'],
] as const

const count = (n: number, one: string, many: string) => `${n.toLocaleString('en-GB')} ${n === 1 ? one : many}`

const day = (iso?: string) =>
  iso ? new Date(iso).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' }) : ''
const undoable = (i: Import) =>
  i.status === 'applied' && !!i.applied_at && Date.now() - Date.parse(i.applied_at) < 30 * 24 * 60 * 60 * 1000

export function ImportSection() {
  const { me, profile: watching } = useWatching()
  const [profile, setProfile] = useState<number | null>(null)
  const profileID = profile ?? watching.id

  return (
    <>
      <p className={home.note}>
        Bring your plays, watchlist, resume points, ratings, hidden shows, lists and library across from your old
        tracker. Download its data export from your settings there, then add the zip here as it is. If it offers more
        than one kind, choose the full backup, not a simple CSV. Some trackers only give you one backup a month, so
        download it when you’re ready to move. If you kept your TV Time export from before it closed, add that zip.
        MDBList has no export, so it takes your API key instead. Nothing is saved until you’ve checked what was found.
      </p>
      <ProfilePicker legend="Import into" profiles={me.profiles} value={profileID} onChange={setProfile} />
      <Imports key={profileID} profileID={profileID} />
    </>
  )
}

function Imports({ profileID }: { profileID: number }) {
  const queries = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const params = { query: { profile_id: profileID } }
  const imports = useQuery({
    queryKey: ['imports', profileID],
    queryFn: async () => (await api.GET('/v1/imports', { params })).data ?? [],
    refetchInterval: (q) => (q.state.data?.some((i) => i.status === 'queued') ? 1000 : false),
  })
  const refresh = () => queries.invalidateQueries({ queryKey: ['imports', profileID] })

  const upload = useMutation({
    mutationFn: async (file: File) => {
      const { error } = await api.POST('/v1/imports', {
        params: { query: { profile_id: profileID, filename: file.name } },
        body: file as unknown as string,
        bodySerializer: (body) => body,
        headers: { 'Content-Type': 'application/zip' },
      })
      if (error) throw error
    },
    onSuccess: refresh,
  })

  const [key, setKey] = useState('')
  const mdblist = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST('/v1/imports/mdblist', {
        params: { query: { profile_id: profileID } },
        body: { key: key.trim() },
      })
      if (error) throw error
    },
    onSuccess: () => {
      setKey('')
      refresh()
    },
  })

  const [letterboxd, setLetterboxd] = useState<{
    source: 'letterboxd' | 'tvtime'
    films: Film[]
    lists: FilmList[]
    known?: Known
    unreadable: string[]
    filename: string
  } | null>(null)
  const read = useMutation({
    mutationFn: async (file: File) => {
      let tvtime = false
      const keep = (name: string, names: string[]) => {
        tvtime = isTVTime(names)
        return tvtime ? tvtimeFile(name) : name.toLowerCase().endsWith('.csv')
      }
      const files = await unzip(file, keep).catch((e) => {
        if (e instanceof Error && e.message === 'not a zip') return null
        throw e
      })
      if (files && tvtime && !hasHistory(files)) throw new Error(noHistory)
      if (files && tvtime) setLetterboxd(fromTVTime(readTVTime(files), file.name))
      else if (files && isLetterboxd(files))
        setLetterboxd({ source: 'letterboxd', ...readLetterboxd(files), filename: file.name })
      else upload.mutate(file)
    },
    onError: (e) => !explained.includes(e.message) && console.error(e),
  })

  const choose = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    upload.reset()
    read.reset()
    mdblist.reset()
    setLetterboxd(null)
    if (file) read.mutate(file)
  }

  const waiting = imports.data?.find((i) => i.status === 'parsed')
  const running = imports.data?.some((i) => i.status === 'queued')
  const past = imports.data?.filter((i) => i.status !== 'parsed') ?? []

  return (
    <>
      <section>
        <h2 className={home.sectionTitle}>
          {letterboxd?.films.length
            ? 'Match your films'
            : letterboxd || waiting
              ? 'Check what was found'
              : 'Add your export'}
        </h2>
        <input ref={input} type="file" accept=".zip,application/zip" hidden onChange={choose} />
        {letterboxd ? (
          <MatchFilms
            source={letterboxd.source}
            known={letterboxd.known}
            films={letterboxd.films}
            lists={letterboxd.lists}
            unreadable={letterboxd.unreadable}
            filename={letterboxd.filename}
            profileID={profileID}
            onDone={() => {
              setLetterboxd(null)
              refresh()
            }}
            onAnother={() => input.current?.click()}
          />
        ) : waiting ? (
          <Review
            key={waiting.id}
            imp={waiting}
            profileID={profileID}
            onAnother={() => input.current?.click()}
            onDone={refresh}
          />
        ) : (
          <div className={styles.pick}>
            <Button
              variant="primary"
              onClick={() => input.current?.click()}
              aria-busy={upload.isPending || read.isPending}
              disabled={upload.isPending || read.isPending || running}
            >
              {upload.isPending || read.isPending ? 'Reading the export…' : 'Choose the zip'}
            </Button>
            <span className={home.note}>
              {running ? 'An import is running. You can add another when it’s done.' : 'Up to 100 MB.'}
            </span>
          </div>
        )}
        {!waiting && !letterboxd && (
          <form
            className={styles.mdblist}
            onSubmit={(e) => {
              e.preventDefault()
              if (key.trim()) mdblist.mutate()
            }}
          >
            <Field
              label="Or paste your MDBList API key"
              value={key}
              onChange={setKey}
              spellCheck={false}
              autoCapitalize="none"
              autoComplete="off"
              hint={
                <>
                  It’s under API access in your{' '}
                  <a href="https://mdblist.com/preferences/" target="_blank" rel="noreferrer">
                    MDBList preferences
                  </a>
                  . Tethr reads your account once and doesn’t keep the key.
                </>
              }
            />
            <Button
              variant="plain"
              type="submit"
              aria-busy={mdblist.isPending}
              disabled={!key.trim() || mdblist.isPending || running}
            >
              {mdblist.isPending ? 'Reading MDBList…' : 'Read my MDBList'}
            </Button>
            {mdblist.isError && <p className={home.error}>{problemMessage(mdblist.error)}</p>}
          </form>
        )}
        {upload.isError && <p className={home.error}>{problemMessage(upload.error)}</p>}
        {read.isError && (
          <p className={home.error}>
            {explained.includes(read.error.message)
              ? read.error.message
              : 'This browser couldn’t open the export. Try again in an up-to-date browser.'}
          </p>
        )}
      </section>

      {past.length > 0 && (
        <section>
          <h2 className={home.sectionTitle}>Imports</h2>
          <ul className={home.rows}>
            {past.map((i) => (
              <PastImport key={i.id} imp={i} profileID={profileID} onDone={refresh} />
            ))}
          </ul>
        </section>
      )}
    </>
  )
}

const noHistory =
  'This looks like a TV Time export, but it doesn’t have the history files Tethr reads, so nothing was sent. Check it’s the whole zip from TV Time.'

const explained = [noHistory, unreadableOut]

function fromTVTime(t: ReturnType<typeof readTVTime>, filename: string) {
  const known: Known = {
    history: [
      ...t.episodes.map((e) => ({
        type: 'episode' as const,
        tvdb: e.tvdb,
        season: e.season,
        number: e.number,
        label: e.label,
        at: e.at,
      })),
      ...t.idFilms.flatMap((f) => f.plays.map((at) => ({ type: 'movie' as const, imdb: f.imdb, label: f.label, at }))),
    ],
    watchlist: [
      ...t.later.map((s) => ({ type: 'show' as const, tvdb: s.tvdb, label: s.label, at: s.at })),
      ...t.idFilms.flatMap((f) =>
        f.listedAt ? [{ type: 'movie' as const, imdb: f.imdb, label: f.label, at: f.listedAt }] : [],
      ),
    ],
    ratings: t.ratings.map((s) => ({ type: 'show', tvdb: s.tvdb, label: s.label, rating: s.rating, at: s.at })),
    dropped: t.dropped.map((s) => ({ type: 'show', tvdb: s.tvdb, label: s.label })),
    episodes: t.episodes.length,
    shows: new Set(t.episodes.flatMap((e) => (e.tvdb ? [e.tvdb] : []))).size,
    films: t.idFilms.length,
    unread: t.unread,
    undated: t.undated,
  }
  return { source: 'tvtime' as const, films: t.films, lists: [], known, unreadable: [], filename }
}

function Review({
  imp,
  profileID,
  onAnother,
  onDone,
}: {
  imp: Import
  profileID: number
  onAnother: () => void
  onDone: () => void
}) {
  const lists = imp.summary.lists
  const [chosen, setChosen] = useState(() => {
    let room = imp.summary.list_room
    const picked: number[] = []
    lists.forEach((l, i) => {
      if (l.snapshot) return
      if (!needsRoom(lists, picked, i) || room-- > 0) picked.push(i)
    })
    return picked
  })
  const apply = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST('/v1/imports/{id}/apply', {
        params: { path: { id: imp.id }, query: { profile_id: profileID } },
        body: lists.length ? { lists: chosen } : undefined,
      })
      if (error) throw error
    },
    onSuccess: onDone,
  })
  const found = parts.filter(([key]) => imp.summary[key].total > 0)
  const unmatched = parts.reduce((n, [key]) => n + imp.summary[key].unmatched, 0)

  return (
    <div className={styles.review}>
      <table className={styles.counts}>
        <thead>
          <tr>
            <th scope="col">
              <span className={home.visuallyHidden}>Type</span>
            </th>
            <th scope="col">{imp.source === 'mdblist' ? 'On MDBList' : 'In the file'}</th>
            <th scope="col">Can’t match</th>
          </tr>
        </thead>
        <tbody>
          {found.map(([key, label]) => (
            <tr key={key}>
              <th scope="row">{label}</th>
              <td>{imp.summary[key].total.toLocaleString('en-GB')}</td>
              <td>{imp.summary[key].unmatched ? imp.summary[key].unmatched.toLocaleString('en-GB') : '–'}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {unmatched > 0 && <Unmatched names={imp.summary.unmatched} total={unmatched} source={imp.source} />}
      {lists.length > 0 && (
        <ListPicker
          lists={lists}
          room={imp.summary.list_room}
          chosen={chosen}
          onChange={setChosen}
          films={imp.source === 'letterboxd'}
        />
      )}
      <p className={home.note}>
        Plays already in your history are skipped, so importing{' '}
        {imp.source === 'mdblist' ? 'again' : 'the same file twice'} is safe.
        {lists.length > 0 && ' Films already on the list they’re going into are skipped too.'} You can undo the whole
        import for 30 days.
      </p>
      <div className={styles.actions}>
        <Button variant="primary" onClick={() => apply.mutate()} aria-busy={apply.isPending}>
          Import
        </Button>
        <Button variant="text" onClick={onAnother}>
          Choose another file
        </Button>
      </div>
      {apply.isError && <p className={home.error}>{problemMessage(apply.error)}</p>}
    </div>
  )
}

const sameName = (a: ImportList, b: ImportList) => a.name.toLowerCase() === b.name.toLowerCase()

const joinsEarlier = (lists: ImportList[], chosen: number[], i: number) =>
  lists.some((o, j) => j < i && chosen.includes(j) && o.unmatched < o.total && sameName(o, lists[i]))

const needsRoom = (lists: ImportList[], chosen: number[], i: number) =>
  !lists[i].existing && lists[i].unmatched < lists[i].total && !joinsEarlier(lists, chosen, i)

function listNote(l: ImportList, earlier: boolean, films: boolean) {
  const matched = l.total - l.unmatched
  let note = films ? plural(l.total, 'film') : plural(l.total, 'item')
  if (l.unmatched) note += `, ${l.unmatched.toLocaleString('en-GB')} ${films ? 'left out' : 'can’t be matched'}`
  note += '.'
  if (earlier) note += ' Goes into the list above with the same name.'
  else if (l.existing) note += ' Adds to your list with this name.'
  else if (!matched) note += ' Nothing to bring across.'
  else if (l.privacy === 'public') note += ' Comes across public.'
  if (l.snapshot && matched) note += ' Fills itself on MDBList, so this is a copy of what’s on it now.'
  if (matched > 10000) note += ` A list holds up to 10,000 ${films ? 'films' : 'items'}.`
  return note
}

function ListPicker({
  lists,
  room,
  chosen,
  onChange,
  films,
}: {
  lists: ImportList[]
  room: number
  chosen: number[]
  onChange: (chosen: number[]) => void
  films: boolean
}) {
  const taken = chosen.filter((i) => needsRoom(lists, chosen, i)).length
  const full = taken >= room && lists.some((_, i) => !chosen.includes(i) && needsRoom(lists, chosen, i))
  const toggle = (i: number) =>
    onChange(chosen.includes(i) ? chosen.filter((c) => c !== i) : [...chosen, i].sort((a, b) => a - b))

  return (
    <fieldset className={styles.lists}>
      <legend>Lists</legend>
      <ul>
        {lists.map((l, i) => {
          const on = chosen.includes(i)
          return (
            // biome-ignore lint/suspicious/noArrayIndexKey: lists are chosen by their place in the import
            <li key={i}>
              <label className={styles.listRow}>
                <input
                  type="checkbox"
                  checked={on}
                  disabled={!on && needsRoom(lists, chosen, i) && taken >= room}
                  onChange={() => toggle(i)}
                />
                <span className={on ? `${listStyles.tickbox} ${listStyles.on}` : listStyles.tickbox}>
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
                  <span className={styles.listName}>{l.name}</span>
                  <span className={styles.listNote}>{listNote(l, joinsEarlier(lists, chosen, i), films)}</span>
                </span>
              </label>
            </li>
          )
        })}
      </ul>
      <p className={home.note}>
        {!full
          ? lists.some((l, i) => chosen.includes(i) && l.privacy === 'public' && needsRoom(lists, chosen, i))
            ? `New lists keep their ${films ? 'films' : 'items'} in the same order. Public ones stay public, and the rest come across private.`
            : `New lists come across as private, with their ${films ? 'films' : 'items'} in the same order.`
          : room > 0
            ? `A profile holds up to 100 lists, so there’s room for ${plural(room, 'more list', 'more lists')}. Untick one to choose another.`
            : 'This profile already has 100 lists. Delete some to bring new ones across.'}
      </p>
    </fieldset>
  )
}

function Unmatched({ names, total, source }: { names: string[]; total: number; source: Import['source'] }) {
  return (
    <details className={styles.unmatched}>
      <summary>
        {source === 'letterboxd'
          ? `${count(total, 'item', 'items')} from films you left out won’t come across`
          : source === 'tvtime'
            ? `${count(total, 'item won’t', 'items won’t')} come across: films you left out, or shows and episodes Tethr couldn’t find`
            : `${
                total === 1
                  ? '1 item has no TMDB, IMDb or TVDB ID, so it'
                  : `${total.toLocaleString('en-GB')} items have no TMDB, IMDb or TVDB ID, so they`
              } won’t come across`}
      </summary>
      <ul>
        {names.map((name, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: names repeat when the same film was watched twice
          <li key={i}>{name}</li>
        ))}
      </ul>
      {total > names.length && <p className={home.note}>And {total - names.length} more.</p>}
    </details>
  )
}

function PastImport({ imp, profileID, onDone }: { imp: Import; profileID: number; onDone: () => void }) {
  const [confirming, setConfirming] = useState(false)
  const undo = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST('/v1/imports/{id}/undo', {
        params: { path: { id: imp.id }, query: { profile_id: profileID } },
      })
      if (error) throw error
    },
    onSuccess: () => {
      setConfirming(false)
      onDone()
    },
  })
  const s = imp.summary
  const made = (s.lists ?? []).filter((l) => l.created).length
  const done = parts.filter(([key]) => s[key].added > 0).map(([key, , one, many]) => count(s[key].added, one, many))
  if (made) done.push(count(made, 'new list', 'new lists'))
  const skipped = parts.reduce((n, [key]) => n + s[key].skipped, 0)
  const full = (s.lists ?? []).reduce((n, l) => n + l.full, 0)

  let status: string
  switch (imp.status) {
    case 'queued':
      status = 'Importing…'
      break
    case 'failed':
      status = 'Didn’t finish, so nothing was changed. Try adding the file again.'
      break
    case 'undone':
      status = `Imported ${day(imp.applied_at)}, undone ${day(imp.undone_at)}.`
      break
    default:
      status = `${day(imp.applied_at)}. ${done.length ? `Added ${done.join(', ')}.` : full ? 'Nothing was added.' : 'Everything was already here.'}`
      if (done.length && skipped) status += ` ${count(skipped, 'item was', 'items were')} already here.`
      if (full)
        status += ` ${count(full, 'film', 'films')} didn’t fit, as a list holds up to 10,000 films and a profile up to 100 lists.`
  }

  return (
    <li className={styles.past}>
      <div className={styles.pastMain}>
        <span className={home.name}>{imp.filename || 'Export file'}</span>
        <span className={home.kind}>{status}</span>
      </div>
      {undoable(imp) && done.length > 0 && (
        <span className={home.rowActions}>
          <Button
            variant="text"
            onClick={() => {
              undo.reset()
              setConfirming(true)
            }}
          >
            Undo
          </Button>
        </span>
      )}
      <Slip open={confirming} onClose={() => setConfirming(false)} title="Undo this import?">
        <SlipBody>
          <p>
            Everything it added comes out: {done.join(', ')}. Anything that was already here before the import stays.
            {made > 0 && ' Lists it made are deleted, unless you’ve added something to them since.'}
          </p>
          {undo.isError && <p className={home.error}>{problemMessage(undo.error)}</p>}
        </SlipBody>
        <SlipFoot>
          <Button variant="danger" onClick={() => undo.mutate()} aria-busy={undo.isPending}>
            Undo the import
          </Button>
          <Button variant="text" onClick={() => setConfirming(false)}>
            Keep it
          </Button>
        </SlipFoot>
      </Slip>
    </li>
  )
}
