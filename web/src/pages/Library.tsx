import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useState } from 'react'
import { api, problemMessage } from '../api/client'
import { useWatching } from '../components/Shell'
import { plural } from '../format'
import styles from './Library.module.css'
import lists from './Lists.module.css'
import { Empty } from './library/Empty'
import { ListView } from './library/ListView'
import { Shop } from './library/Shop'
import { type Format, loaded, n, type Page, type Query } from './library/shared'

const kinds = [
  { value: '', label: 'Everything' },
  { value: 'movie', label: 'Films' },
  { value: 'show', label: 'Shows' },
] as const

const formatFilters: { value: Format | ''; label: string }[] = [
  { value: '', label: 'Any format' },
  { value: 'uhd', label: '4K' },
  { value: 'bluray', label: 'Blu-ray' },
  { value: 'dvd', label: 'DVD' },
  { value: 'vhs', label: 'VHS' },
  { value: 'digital', label: 'Digital' },
]

const stored = () => {
  try {
    return localStorage.getItem('tethr.library.view') === 'list' ? 'list' : 'shop'
  } catch {
    return 'shop'
  }
}

export function Library() {
  const { profile } = useWatching()
  const [view, setView] = useState<'shop' | 'list'>(stored)
  const [words, setWords] = useState('')
  const [kind, setKind] = useState<'' | 'movie' | 'show'>('')
  const [format, setFormat] = useState<Format | ''>('')
  const [only, setOnly] = useState<{ label: string; query: Query } | null>(null)
  const totals = useQuery({
    queryKey: ['library', profile.id, 'totals'],
    queryFn: () => loaded(api.GET('/v1/library', { params: { query: { profile_id: profile.id, limit: 1 } } })),
  })

  const choose = (v: 'shop' | 'list') => {
    setView(v)
    try {
      localStorage.setItem('tethr.library.view', v)
    } catch {}
  }
  const filters: Query = {
    profile_id: profile.id,
    q: words.trim() || undefined,
    type: kind || undefined,
    format: format || undefined,
    ...only?.query,
  }
  const listing = view === 'list' || !!words.trim() || !!only || !!kind || !!format
  const t = totals.data

  if (t && t.total === 0) return <Empty profileID={profile.id} />

  return (
    <div className={lists.page}>
      <header className={lists.head}>
        <h1 className={lists.title}>Library</h1>
        {totals.isError && <p className={lists.error}>{problemMessage(totals.error)}</p>}
        <p className={lists.lead}>
          {t && (
            <>
              <strong>{plural(t.total, 'thing')} you own</strong>
              {[t.uhd && `${n(t.uhd)} in 4K`, t.tape && `${n(t.tape)} on tape`, t.lent && `${n(t.lent)} lent out`]
                .filter(Boolean)
                .map((x, i, all) => `${i === 0 ? ', ' : i === all.length - 1 ? ' and ' : ', '}${x}`)
                .join('')}
              . {lead(t)}
            </>
          )}
        </p>
        <p className={styles.soon}>
          <strong>Coming soon:</strong> let your Plex, Jellyfin or Emby server fill these shelves. Until then, add
          copies by hand, from <Link to="/import">an export that includes your collection</Link>, or from an app that
          syncs one.
        </p>
        {!listing && <Key />}
      </header>

      <div className={`${lists.filters} ${styles.tools}`}>
        <input
          className={styles.find}
          type="search"
          value={words}
          onChange={(e) => setWords(e.target.value)}
          placeholder="Find something you own"
          aria-label="Find something you own"
          maxLength={100}
        />
        <Options name="kind" value={kind} options={kinds} onChange={setKind} legend="Films or shows" />
        <Options name="format" value={format} options={formatFilters} onChange={setFormat} legend="Format" />
        {only && (
          <span className={lists.faint}>
            Only <strong>{only.label}</strong>{' '}
            <button type="button" className={lists.textButton} onClick={() => setOnly(null)}>
              Show everything
            </button>
          </span>
        )}
        <span className={styles.view}>
          <Options
            name="view"
            value={listing ? 'list' : 'shop'}
            options={[
              { value: 'shop', label: 'Shop' },
              { value: 'list', label: 'List' },
            ]}
            onChange={(v) => {
              setOnly(null)
              choose(v)
            }}
            legend="View"
          />
        </span>
      </div>

      {listing ? (
        <ListView query={filters} />
      ) : (
        <Shop
          profileID={profile.id}
          onMore={(label, query) => {
            setOnly({ label, query })
            window.scrollTo({ top: 0 })
          }}
        />
      )}
    </div>
  )
}

function lead(t: Page) {
  const share = t.total ? Math.round((t.watched / t.total) * 100) : 0
  const hours = Math.round(t.nobody_minutes / 60)
  return [
    hours ? `You’ve played ${share}% of these titles,` : `You’ve played ${share}% of these titles`,
    hours ? `and nobody here has played ${plural(hours, 'hour')} of what’s on the shelves` : '',
  ]
    .filter(Boolean)
    .join(' ')
    .concat('.')
}

function Key() {
  return (
    <ul className={styles.key} aria-label="What the marks on the shelves mean">
      <li>
        <span className={`${styles.keySpine} ${styles.keyDigital}`} aria-hidden="true" />
        Digital copy
      </li>
      <li>
        <span className={`${styles.keySpine} ${styles.keyLent}`} aria-hidden="true" />
        Lent out
      </li>
      <li>
        <span className={`${styles.keySpine} ${styles.keyGap}`} aria-hidden="true" />
        Season you don’t have
      </li>
      <li>
        <span className={`${styles.keySpine} ${styles.keyStripe}`} aria-hidden="true" />
        Released 1975 to 1999
      </li>
      <li>
        <span className={styles.sticker}>4K</span> Picture and sound
      </li>
    </ul>
  )
}

function Options<T extends string>({
  name,
  value,
  options,
  onChange,
  legend,
}: {
  name: string
  value: T
  options: readonly { value: T; label: string }[]
  onChange: (v: T) => void
  legend: string
}) {
  return (
    <fieldset className={lists.options}>
      <legend className={lists.hidden}>{legend}</legend>
      {options.map((o) => (
        <label key={o.value} className={o.value === value ? `${lists.option} ${lists.chosen}` : lists.option}>
          <input type="radio" name={name} checked={o.value === value} onChange={() => onChange(o.value)} />
          {o.label}
        </label>
      ))}
    </fieldset>
  )
}
