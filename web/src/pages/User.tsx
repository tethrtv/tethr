import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useRouterState } from '@tanstack/react-router'
import { type ReactNode, useState } from 'react'
import { api, type Me } from '../api/client'
import { useWatching } from '../components/Shell'
import { Slip } from '../components/Slip'
import { EditProfile } from './Home'
import styles from './Lists.module.css'
import { goesOutside, ListRow } from './MyLists'
import own from './Profile.module.css'
import { FollowButton, People, ProfileSections } from './Social'
import { Station } from './Station'
import { TheirYearPage } from './Year'

type Profile = Me['profiles'][number]
type Tab = 'profile' | 'history' | 'year'

function useUser(username: string, profileID?: number) {
  return useQuery({
    queryKey: ['user', username, profileID ?? 0],
    queryFn: async () => {
      const { data, response } = await api.GET('/v1/users/{username}', {
        params: { path: { username }, query: profileID ? { profile_id: profileID } : {} },
      })
      if (response.status === 404 || response.status === 403) return null
      if (!data) throw new Error('could not load the page')
      return data
    },
  })
}

export function UserPage({ username, profileID }: { username: string; profileID?: number }) {
  const user = useUser(username, profileID)

  if (user.data === null) {
    return (
      <div className={styles.page}>
        <header className={styles.head}>
          <h1 className={styles.title}>Nobody here</h1>
          <p className={styles.lead}>There’s nobody called @{username}, or their page isn’t open to this profile.</p>
        </header>
      </div>
    )
  }
  if (!user.data) return null
  const u = user.data
  if (u.username === 'tethr') return <Station user={u} />

  return (
    <div className={styles.page}>
      <title>{`@${u.username} · Tethr`}</title>
      <header className={styles.head}>
        <h1 className={styles.title}>{u.name ?? `@${u.username}`}</h1>
        <p className={styles.lead}>
          {u.name && <span className={styles.code}>@{u.username}. </span>}
          {u.private ? 'Their profile is private, so you only see what they share.' : 'What they share on Tethr.'}
        </p>
        {profileID && <FollowButton user={u} profileID={profileID} />}
      </header>
      <ProfileSections user={u} />
      <SharedLists lists={u.lists} />
    </div>
  )
}

export function YourProfile() {
  const { profile } = useWatching()
  const user = useUser(profile.username, profile.id)
  const [stranger, setStranger] = useState(false)
  const outside = goesOutside(profile.kind)
  const shown = user.data?.lists.filter((l) => (stranger ? l.privacy === 'public' : l.privacy !== 'private'))
  const sharing = profile.sharing
  const sections = user.data && {
    ...user.data,
    recent: !stranger || sharing.recent === 'public' ? user.data.recent : undefined,
    ratings: !stranger || sharing.ratings === 'public' ? user.data.ratings : undefined,
    favourites: !stranger || sharing.favourites === 'public' ? user.data.favourites : undefined,
    years: !stranger || sharing.year === 'public' ? user.data.years : undefined,
  }
  const hidden = Object.values(sharing).filter((v) => v === 'private').length

  return (
    <Yours
      tab="profile"
      stranger={stranger}
      note={
        <p className={own.seenBy}>
          {stranger
            ? 'This is what someone outside your household sees.'
            : outside
              ? 'This is what your household sees.'
              : 'Only your household can open this page.'}{' '}
          {outside && (
            <button type="button" className={styles.textButton} onClick={() => setStranger(!stranger)}>
              {stranger ? 'See it as your household does' : 'See it as a stranger'}
            </button>
          )}
        </p>
      }
    >
      {(user.isError || user.data === null) && (
        <p className={styles.quiet}>Tethr couldn’t load your profile. Try again in a moment.</p>
      )}
      {sections && <ProfileSections user={sections} mine />}
      {!stranger && hidden > 0 && (
        <p className={own.foot}>
          {hidden === 4
            ? 'Your recent plays, ratings, favourites and stats are only shown to you.'
            : 'Some parts of your profile are only shown to you.'}{' '}
          <Link to="/account/$section" params={{ section: 'privacy' }}>
            Choose who sees what
          </Link>
          .
        </p>
      )}
      {shown && (
        <SharedLists lists={shown}>
          {!stranger && (
            <p className={own.foot}>
              Lists only you can see stay on <Link to="/lists">Lists</Link>.
            </p>
          )}
        </SharedLists>
      )}
      {!stranger && outside && <People profileID={profile.id} />}
    </Yours>
  )
}

function SharedLists({
  lists,
  children,
}: {
  lists: NonNullable<ReturnType<typeof useUser>['data']>['lists']
  children?: ReactNode
}) {
  return (
    <section>
      <h2 className={styles.sectionTitle}>Lists</h2>
      {lists.length === 0 ? (
        <p className={styles.quiet}>Nothing shared yet.</p>
      ) : (
        <ol className={styles.rows}>
          {lists.map((l) => (
            <ListRow key={l.id} list={l} />
          ))}
        </ol>
      )}
      {children}
    </section>
  )
}

export function TheirYear({ username, year, profileID }: { username: string; year: number; profileID?: number }) {
  return (
    <div className={styles.page}>
      <title>{`@${username} · ${year || 'All time'} · Tethr`}</title>
      <p>
        <Link to="/@{$username}" params={{ username }} className={styles.textButton}>
          @{username}
        </Link>
      </p>
      <TheirYearPage key={`${username}/${year}`} year={year} username={username} profileID={profileID} />
    </div>
  )
}

const seenBy = (p: Profile) =>
  !goesOutside(p.kind)
    ? 'Only your household sees this profile.'
    : p.private
      ? 'Only your household sees your name. Anyone else sees your username and whatever you share with everyone.'
      : 'Anyone can see your name and whatever you share with everyone.'

export function Yours({
  tab,
  stranger = false,
  note,
  children,
}: {
  tab: Tab
  stranger?: boolean
  note?: ReactNode
  children: ReactNode
}) {
  const { profile } = useWatching()
  const queries = useQueryClient()
  const navigate = useNavigate()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const [editing, setEditing] = useState(false)
  const [name, setName] = useState(profile.name)
  const [username, setUsername] = useState(profile.username)
  const year = new Date().getFullYear()
  const nameHidden = stranger && (profile.private || profile.kind === 'kids')

  const edit = () => {
    setName(profile.name)
    setUsername(profile.username)
    setEditing(true)
  }
  const changed = () => {
    queries.invalidateQueries({ queryKey: ['me'] })
    queries.invalidateQueries({ queryKey: ['user'] })
    const rest = path.replace(/^\/@[^/]+/, '')
    if (username !== profile.username) navigate({ to: `/@${username}${rest}`, replace: true })
  }

  const params = { username: profile.username }
  const mark = (key: Tab) => ({
    className: key === tab ? `${own.tab} ${own.active}` : own.tab,
    'aria-current': key === tab ? ('page' as const) : undefined,
  })

  return (
    <div className={styles.page}>
      {tab === 'profile' && <title>{`@${profile.username} · Tethr`}</title>}
      <div className={own.top}>
        <header className={styles.head}>
          <h1 className={styles.title}>{nameHidden ? `@${profile.username}` : profile.name}</h1>
          <p className={styles.lead}>
            {!nameHidden && <span className={styles.code}>@{profile.username}. </span>}
            {seenBy(profile)}
          </p>
          <p>
            <button type="button" className={styles.textButton} onClick={edit}>
              Change details
            </button>
          </p>
        </header>
        <nav className={own.tabs} aria-label="Your profile">
          <Link to="/@{$username}" params={params} {...mark('profile')}>
            Profile
          </Link>
          <Link to="/@{$username}/history" params={params} {...mark('history')}>
            History
          </Link>
          <Link to="/@{$username}/$year" params={{ ...params, year: String(year) }} {...mark('year')}>
            Stats
          </Link>
        </nav>
        {note}
      </div>
      {children}
      <Slip open={editing} onClose={() => setEditing(false)} title="Change your details">
        <EditProfile
          key={String(editing)}
          profile={profile}
          name={name}
          username={username}
          setName={setName}
          setUsername={setUsername}
          onClose={() => setEditing(false)}
          onChange={changed}
        />
      </Slip>
    </div>
  )
}
