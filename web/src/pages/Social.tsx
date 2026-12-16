import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { api, problemMessage } from '../api/client'
import type { components } from '../api/schema'
import { Button } from '../components/Button'
import { Cover } from '../components/Cover'
import { Rated } from '../components/Stars'
import { TitleLink } from '../components/TitleLink'
import { dayLabel, ep } from '../format'
import { useNear } from '../near'
import { useDetails } from '../tmdb'
import lists from './Lists.module.css'
import styles from './Social.module.css'

type User = components['schemas']['User']
type Item = components['schemas']['Item']
type Person = components['schemas']['Follower']

const kindOf = (i: Item) => (i.type === 'movie' ? 'movie' : 'show')
const onDay = (day: string) => dayLabel(`${day}T12:00:00`)

export function hasSections(u: User) {
  return !!(u.recent || u.ratings || u.favourites || u.years)
}

export function ProfileSections({ user, mine }: { user: User; mine?: boolean }) {
  const they = mine ? 'You' : 'They'
  return (
    <>
      {user.recent && (
        <section>
          <h2 className={lists.sectionTitle}>Recently watched</h2>
          {user.recent.length === 0 ? (
            <p className={lists.quiet}>{they} haven’t watched anything yet.</p>
          ) : (
            <Days plays={user.recent} />
          )}
        </section>
      )}
      {user.ratings && (
        <section>
          <h2 className={lists.sectionTitle}>Ratings</h2>
          {user.ratings.length === 0 ? (
            <p className={lists.quiet}>{they} haven’t rated anything yet.</p>
          ) : (
            <ol className={styles.rows}>
              {user.ratings.map((r) => (
                <Thing key={`${r.item.title.ids.tethr}`} item={r.item} note={onDay(r.day)}>
                  <Rated rating={r.rating} small />
                </Thing>
              ))}
            </ol>
          )}
        </section>
      )}
      {user.favourites && (
        <section>
          <h2 className={lists.sectionTitle}>Favourites</h2>
          {user.favourites.length === 0 ? (
            <p className={lists.quiet}>Films and shows rated 9 or 10 out of 10 show up here.</p>
          ) : (
            <ul className={styles.shelf}>
              {user.favourites.map((i) => (
                <Favourite key={i.title.ids.tethr} item={i} />
              ))}
            </ul>
          )}
        </section>
      )}
      {user.years && user.years.length > 0 && (
        <section>
          <h2 className={lists.sectionTitle}>Stats</h2>
          <p className={styles.years}>
            <Link to="/@{$username}/$year" params={{ username: user.username, year: 'all' }} className={styles.year}>
              All time
            </Link>
            {user.years.map((y) => (
              <Link
                key={y}
                to="/@{$username}/$year"
                params={{ username: user.username, year: String(y) }}
                className={styles.year}
              >
                {y === new Date().getFullYear() ? `${y} so far` : y}
              </Link>
            ))}
          </p>
        </section>
      )}
    </>
  )
}

function Days({ plays }: { plays: NonNullable<User['recent']> }) {
  const days: { day: string; plays: { key: string; item: Item }[] }[] = []
  const seen = new Map<string, number>()
  for (const p of plays) {
    const id = `${p.day}-${p.item.title.ids.tethr}-${p.item.episode?.ids.tethr ?? 0}`
    const n = (seen.get(id) ?? 0) + 1
    seen.set(id, n)
    const play = { key: `${id}-${n}`, item: p.item }
    const last = days[days.length - 1]
    if (last?.day === p.day) last.plays.push(play)
    else days.push({ day: p.day, plays: [play] })
  }
  return (
    <div className={styles.days}>
      {days.map((d) => (
        <div key={d.day}>
          <h3 className={styles.day}>{onDay(d.day)}</h3>
          <ol className={styles.rows}>
            {d.plays.map((p) => (
              <Thing key={p.key} item={p.item} />
            ))}
          </ol>
        </div>
      ))}
    </div>
  )
}

function Thing({ item, note, children }: { item: Item; note?: string; children?: ReactNode }) {
  const kind = kindOf(item)
  const [ref, near] = useNear<HTMLLIElement>()
  const meta = useDetails(kind, item.title.ids.tmdb, near)
  const name = meta?.name ?? item.title.name ?? 'Untitled'
  const year = item.title.year ?? meta?.year
  return (
    <li ref={ref} className={styles.thing}>
      <Cover id={item.title.ids.tethr ?? 0} name={name} poster={meta?.poster} size="xs" />
      <span className={lists.main}>
        <TitleLink type={kind} slug={item.title.slug} className={`${lists.entryTitle} ${lists.titleLink}`}>
          {name}
        </TitleLink>
        <span className={lists.quiet}>
          {item.episode ? (
            <span className={lists.code}>{ep(item.episode.season, item.episode.number)}</span>
          ) : (
            `${kind === 'movie' ? 'Film' : 'Show'}${year ? `, ${year}` : ''}`
          )}
        </span>
      </span>
      <span className={styles.side}>
        {children}
        {note && <span className={lists.faint}>{note}</span>}
      </span>
    </li>
  )
}

function Favourite({ item }: { item: Item }) {
  const kind = kindOf(item)
  const [ref, near] = useNear<HTMLLIElement>()
  const meta = useDetails(kind, item.title.ids.tmdb, near)
  const name = meta?.name ?? item.title.name ?? 'Untitled'
  return (
    <li ref={ref}>
      <TitleLink type={kind} slug={item.title.slug} className={styles.favourite}>
        <Cover id={item.title.ids.tethr ?? 0} name={name} poster={meta?.poster} size="l" />
        <span>{name}</span>
      </TitleLink>
    </li>
  )
}

export function FollowButton({ user, profileID }: { user: User; profileID: number }) {
  const queries = useQueryClient()
  const follow = useMutation({
    mutationFn: async () => {
      const params = { path: { username: user.username }, query: { profile_id: profileID } }
      const { error } = user.following
        ? await api.DELETE('/v1/users/{username}/follow', { params })
        : await api.PUT('/v1/users/{username}/follow', { params })
      if (error) throw error
    },
    onSuccess: () => {
      queries.invalidateQueries({ queryKey: ['user', user.username] })
      queries.invalidateQueries({ queryKey: ['following', profileID] })
      queries.invalidateQueries({ queryKey: ['following-activity', profileID] })
    },
  })
  if (!user.can_follow && !user.following) return null
  return (
    <div className={styles.follow}>
      <Button
        variant={user.following ? 'plain' : 'primary'}
        onClick={() => follow.mutate()}
        disabled={follow.isPending}
        aria-pressed={user.following}
      >
        {user.following ? 'Following' : 'Follow'}
      </Button>
      <span className={lists.faint}>
        {user.following
          ? 'What they share with everyone turns up on your Today page.'
          : 'See what they share with everyone on your Today page.'}
      </span>
      {follow.isError && <p className={lists.quiet}>{problemMessage(follow.error)}</p>}
    </div>
  )
}

export function People({ profileID }: { profileID: number }) {
  const queries = useQueryClient()
  const following = useQuery({
    queryKey: ['following', profileID],
    queryFn: async () => {
      const { data, error } = await api.GET('/v1/following', { params: { query: { profile_id: profileID } } })
      if (error) throw error
      return data
    },
  })
  const followers = useQuery({
    queryKey: ['followers', profileID],
    queryFn: async () => {
      const { data, error } = await api.GET('/v1/followers', { params: { query: { profile_id: profileID } } })
      if (error) throw error
      return data
    },
  })
  const remove = useMutation({
    mutationFn: async (username: string) => {
      const { error } = await api.DELETE('/v1/followers/{username}', {
        params: { path: { username }, query: { profile_id: profileID } },
      })
      if (error) throw error
    },
    onSuccess: () => queries.invalidateQueries({ queryKey: ['followers', profileID] }),
  })

  return (
    <>
      <section>
        <h2 className={lists.sectionTitle}>Following</h2>
        {following.isError ? (
          <p className={lists.quiet}>Tethr couldn’t load who you follow. Try again in a moment.</p>
        ) : following.data?.length === 0 ? (
          <p className={lists.quiet}>Nobody yet. Follow people from their profile page.</p>
        ) : (
          <PersonList people={following.data ?? []} />
        )}
      </section>
      <section>
        <h2 className={lists.sectionTitle}>Followers</h2>
        {followers.isError ? (
          <p className={lists.quiet}>Tethr couldn’t load your followers. Try again in a moment.</p>
        ) : followers.data?.length === 0 ? (
          <p className={lists.quiet}>Nobody follows you yet. Followers only ever see what you show everyone.</p>
        ) : (
          <PersonList
            people={followers.data ?? []}
            onRemove={(username) => remove.mutate(username)}
            removing={remove.isPending ? remove.variables : undefined}
          />
        )}
        {remove.isError && <p className={lists.quiet}>{problemMessage(remove.error)}</p>}
      </section>
    </>
  )
}

function PersonList({
  people,
  onRemove,
  removing,
}: {
  people: Person[]
  onRemove?: (username: string) => void
  removing?: string
}) {
  return (
    <ol className={styles.rows}>
      {people.map((p) => (
        <li key={p.username} className={styles.person}>
          <Link to="/@{$username}" params={{ username: p.username }} className={lists.titleLink}>
            <strong>{p.name ?? `@${p.username}`}</strong>
          </Link>
          {p.name && <span className={lists.code}>@{p.username}</span>}
          {onRemove && (
            <button
              type="button"
              className={`${lists.textButton} ${lists.remove}`}
              disabled={removing === p.username}
              onClick={() => onRemove(p.username)}
            >
              Remove
            </button>
          )}
        </li>
      ))}
    </ol>
  )
}

const parts = [
  { key: 'recent', label: 'Recently watched', note: 'Your last 20 plays, by day. Never the time.' },
  { key: 'ratings', label: 'Ratings', note: 'Your latest ratings of films and shows.' },
  { key: 'favourites', label: 'Favourites', note: 'Up to 50 films and shows you’ve rated 9 or 10.' },
  { key: 'year', label: 'Your stats', note: 'All time and each year, without the times you watched.' },
] as const

const levels = [
  { value: 'private', label: 'Only you' },
  { value: 'household', label: 'The household' },
  { value: 'public', label: 'Anyone' },
] as const

export function ProfilePrivacy({ profile }: { profile: components['schemas']['Profile'] }) {
  const queries = useQueryClient()
  const outside = profile.kind !== 'kids' && profile.kind !== 'guest'
  const save = useMutation({
    mutationFn: async (sharing: components['schemas']['SharingChanges']) => {
      const { error } = await api.PATCH('/v1/profiles/{id}', {
        params: { path: { id: profile.id } },
        body: { sharing },
      })
      if (error) throw error
    },
    onSuccess: () => {
      queries.invalidateQueries({ queryKey: ['me'] })
      queries.invalidateQueries({ queryKey: ['user', profile.username] })
    },
  })
  return (
    <section className={styles.privacy}>
      <p className={lists.quiet}>
        What your profile page at{' '}
        <Link to="/@{$username}" params={{ username: profile.username }}>
          @{profile.username}
        </Link>{' '}
        shows, and who sees it. {outside ? 'Anyone includes people who follow you.' : ''}
      </p>
      <ol className={styles.rows}>
        {parts.map((p) => (
          <li key={p.key} className={styles.part}>
            <label htmlFor={`share-${p.key}`} className={lists.main}>
              <strong>{p.label}</strong>
              <span className={lists.quiet}>{p.note}</span>
            </label>
            <select
              id={`share-${p.key}`}
              value={profile.sharing[p.key]}
              disabled={save.isPending}
              onChange={(e) => save.mutate({ [p.key]: e.target.value as 'private' | 'household' | 'public' })}
            >
              {levels
                .filter((l) => outside || l.value !== 'public')
                .map((l) => (
                  <option key={l.value} value={l.value}>
                    {l.label}
                  </option>
                ))}
            </select>
          </li>
        ))}
      </ol>
      {save.isError && <p className={lists.quiet}>{problemMessage(save.error)}</p>}
      <KeptOff profileID={profile.id} />
    </section>
  )
}

function KeptOff({ profileID }: { profileID: number }) {
  const queries = useQueryClient()
  const kept = useQuery({
    queryKey: ['kept-off', profileID],
    queryFn: async () => {
      const { data, error } = await api.GET('/v1/profile/hidden', { params: { query: { profile_id: profileID } } })
      if (error) throw error
      return data
    },
  })
  const putBack = useMutation({
    mutationFn: async (id: number) => {
      const { error } = await api.DELETE('/v1/profile/hidden/{id}', {
        params: { path: { id }, query: { profile_id: profileID } },
      })
      if (error) throw error
    },
    onSuccess: () => {
      queries.invalidateQueries({ queryKey: ['kept-off', profileID] })
      queries.invalidateQueries({ queryKey: ['title'] })
      queries.invalidateQueries({ queryKey: ['user'] })
    },
  })
  return (
    <div>
      <h3 className={styles.subhead}>Kept off your profile</h3>
      <p className={lists.quiet}>
        Films and shows you keep off never appear on your profile, in the year others see or for people who follow you.
        Choose Keep off my profile on a film or show’s page.
      </p>
      {kept.isError && <p className={lists.quiet}>Tethr couldn’t load them. Try again in a moment.</p>}
      {!!kept.data?.length && (
        <ol className={styles.rows}>
          {kept.data.map((k) => (
            <Thing key={k.item.title.ids.tethr} item={k.item}>
              <button
                type="button"
                className={`${lists.textButton} ${lists.remove}`}
                disabled={putBack.isPending}
                onClick={() => putBack.mutate(k.item.title.ids.tethr ?? 0)}
              >
                Put back
              </button>
            </Thing>
          ))}
        </ol>
      )}
      {putBack.isError && <p className={lists.quiet}>{problemMessage(putBack.error)}</p>}
    </div>
  )
}
