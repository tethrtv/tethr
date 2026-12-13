import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { api, problemMessage } from '../../api/client'
import type { components } from '../../api/schema'
import { Button } from '../../components/Button'
import { Cover } from '../../components/Cover'
import { useToast } from '../../components/Toast'
import styles from '../Library.module.css'
import lists from '../Lists.module.css'
import { CopySlip } from './CopySlip'
import { alreadyOwned, loaded, useRefreshLibrary } from './shared'

export const ghosts = [
  28, 26, 30, 50, 26, 28, 30, 26, 50, 28, 26, 30, 28, 26, 50, 30, 28, 26, 28, 30, 26, 50, 28, 26, 30, 28,
].map((width, i) => ({ width, id: `ghost-${i}` }))

export function Empty({ profileID }: { profileID: number }) {
  return (
    <div className={lists.page}>
      <header className={lists.head}>
        <h1 className={lists.title}>Library</h1>
        <p className={lists.lead}>
          Everything you own in one place: discs, tapes and digital copies now, and what’s on your media server soon.{' '}
          <strong>Nothing’s on the shelves yet.</strong>
        </p>
      </header>
      <section className={`${styles.aisle} ${styles.bare}`} aria-hidden="true">
        <div className={styles.sign}>
          <span className={styles.plate}>New in</span>
        </div>
        <div className={styles.shelf}>
          {ghosts.map((g) => (
            <span
              key={g.id}
              className={styles.ghost}
              style={{ width: g.width, height: g.width === 50 ? 228 : g.width === 30 ? 216 : 192 }}
            />
          ))}
        </div>
        <div className={styles.edge} />
      </section>

      <h2 className={lists.sectionTitle}>Media servers, coming soon</h2>
      <ul className={styles.ways}>
        <li className={styles.way}>
          <h3>Jellyfin</h3>
          <p>
            Tethr for Jellyfin will fill your shelves from your server, with each file’s quality, and keep them up to
            date.
          </p>
          <span className={lists.faint}>Coming soon</span>
        </li>
        <li className={styles.way}>
          <h3>Plex or Emby</h3>
          <p>
            A small helper that runs next to your server and sends your library across, so your sign-in never leaves
            your house.
          </p>
          <span className={lists.faint}>Coming soon</span>
        </li>
      </ul>

      <h2 className={lists.sectionTitle}>Add something by hand</h2>
      <p className={lists.quiet}>
        Find the film or show, then use <strong>Add to your library</strong> on its page. Or search here:
      </p>
      <AddSearch profileID={profileID} />
    </div>
  )
}

export function AddSearch({ profileID }: { profileID: number }) {
  const refresh = useRefreshLibrary()
  const toast = useToast()
  const [words, setWords] = useState('')
  const [adding, setAdding] = useState<components['schemas']['Item'] | null>(null)
  const found = useQuery({
    queryKey: ['catalogue-search', words.trim()],
    enabled: words.trim().length >= 2,
    queryFn: () => loaded(api.GET('/v1/search', { params: { query: { q: words.trim() } } })),
  })
  return (
    <div>
      <input
        className={styles.find}
        type="search"
        value={words}
        onChange={(e) => setWords(e.target.value)}
        placeholder="Find a film or show you own"
        aria-label="Find a film or show you own"
        style={{ width: '100%', maxWidth: 420 }}
      />
      <div style={{ marginTop: 16 }}>
        {found.isError && <p className={lists.error}>{problemMessage(found.error)}</p>}
        {found.data?.slice(0, 5).map((r) => (
          <div key={r.title.ids.tethr} className={styles.found}>
            <Cover id={r.title.ids.tethr ?? 0} name={r.title.name} size="s" />
            <span>
              <strong>{r.title.name}</strong>
              <span className={lists.faint}>
                {' '}
                {r.title.year} · {r.type === 'show' ? 'Show' : 'Film'}
              </span>
            </span>
            <Button variant="plain" onClick={() => setAdding(r)}>
              Add
            </Button>
          </div>
        ))}
      </div>
      <CopySlip
        open={!!adding}
        onClose={() => setAdding(null)}
        title={`Add ${adding?.title.name ?? ''}`}
        save={async (details) => {
          if (!adding) return
          const result = await loaded(
            api.POST('/v1/library', {
              params: { query: { profile_id: profileID } },
              body: { items: [{ ...details, item: { type: adding.type, ids: { tethr: adding.title.ids.tethr } } }] },
            }),
          )
          if (result.not_found.length)
            throw new Error('Tethr doesn’t know that title yet, so it can’t go on your shelves.')
          if (!result.added) toast({ text: alreadyOwned })
          refresh()
        }}
      />
    </div>
  )
}
