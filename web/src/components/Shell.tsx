import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate, useRouterState } from '@tanstack/react-router'
import { createContext, type ReactNode, useContext, useEffect, useRef, useState } from 'react'
import { api, type Me, problemMessage } from '../api/client'
import { useSignedIn } from '../pages/connect'
import { Mark } from './Mark'
import { Search } from './Search'
import styles from './Shell.module.css'
import { Slip, SlipBody } from './Slip'

const links = [
  { to: '/', label: 'Today' },
  { to: '/up-next', label: 'Up next' },
  { to: '/library', label: 'Library' },
  { to: '/lists', label: 'Lists' },
] as const

type Watching = { me: Me; profile: Me['profiles'][number] }
const WatchingContext = createContext<Watching | null>(null)

export function useWatching() {
  const w = useContext(WatchingContext)
  if (!w) throw new Error('useWatching needs a Shell')
  return w
}

function stored() {
  try {
    return Number(localStorage.getItem('tethr.profile')) || 0
  } catch {
    return 0
  }
}

export const section = (path: string, username: string) =>
  path === '/watchlist' || path.startsWith('/lists/') || /^\/@[^/]+\/lists\//.test(path)
    ? '/lists'
    : path === '/account' ||
        path.startsWith('/account/') ||
        path === '/media-servers' ||
        path === `/@${username}` ||
        path.startsWith(`/@${username}/`)
      ? 'you'
      : path

export function Shell({ children }: { children: ReactNode }) {
  const me = useSignedIn()
  const navigate = useNavigate()
  const pathname = useRouterState({ select: (s) => s.location.pathname })
  const [chosen, setChosen] = useState(stored)
  const [menu, setMenu] = useState(false)
  const [sheet, setSheet] = useState(false)

  if (!me) return null
  const profile = me.profiles.find((p) => p.id === chosen) ?? me.profiles[0]
  const path = section(pathname, profile.username)
  const choose = (id: number) => {
    const next = me.profiles.find((p) => p.id === id)
    setChosen(id)
    try {
      localStorage.setItem('tethr.profile', String(id))
    } catch {}
    const rest = pathname.match(/^\/@([^/]+)(\/(history|\d{4}))?$/)
    if (next && rest?.[1] === profile.username) navigate({ to: `/@${next.username}${rest[2] ?? ''}` })
  }
  const close = () => {
    setMenu(false)
    setSheet(false)
  }

  return (
    <WatchingContext.Provider value={{ me, profile }}>
      <div className={styles.shell}>
        <header className={styles.topbar}>
          <div className={styles.row}>
            <Link to="/" className={styles.wordmark} aria-label="Tethr, today">
              <Mark />
              tethr
            </Link>
            <nav className={styles.nav} aria-label="Main">
              {links.map((l) => (
                <Link
                  key={l.to}
                  to={l.to}
                  className={path === l.to ? `${styles.link} ${styles.active}` : styles.link}
                  aria-current={path === l.to ? 'page' : undefined}
                >
                  {l.label}
                </Link>
              ))}
            </nav>
            <Search key={profile.id} profileID={profile.id} />
            <NameMenu name={profile.name} open={menu} setOpen={setMenu} active={path === 'you'}>
              <YouLinks me={me} profile={profile} choose={choose} onPick={close} />
            </NameMenu>
          </div>
        </header>

        <main className={styles.main}>{children}</main>

        <footer className={styles.footer}>
          <div className={styles.footerRow}>
            <span className={styles.credit}>
              <img
                src="https://www.themoviedb.org/assets/v4/logos/v2/blue_short-8e7b30f73a4020692ccca9c88bafe5dcb6f8a62a4c6bc55cd9ba82bb2cd95f6c.svg"
                alt="TMDB"
                height="12"
              />
              <span className={styles.faint}>
                Details and images from TMDB. Tethr uses the TMDB API but isn’t endorsed or certified by TMDB.
              </span>
            </span>
            <span className={styles.faint}>
              Free and open source. <Link to="/terms">Terms</Link> · <Link to="/privacy">Privacy</Link>
            </span>
          </div>
        </footer>

        <nav className={styles.tabbar} aria-label="Main">
          {links.map((l) => (
            <Link key={l.to} to={l.to} className={path === l.to ? `${styles.tab} ${styles.active}` : styles.tab}>
              {l.label}
            </Link>
          ))}
          <button
            type="button"
            className={path === 'you' ? `${styles.tab} ${styles.active}` : styles.tab}
            onClick={() => setSheet(true)}
          >
            {profile.name.length <= 8 ? profile.name : 'You'}
          </button>
        </nav>
        <Slip open={sheet} onClose={() => setSheet(false)} title={profile.name}>
          <SlipBody>
            <YouLinks me={me} profile={profile} choose={choose} onPick={close} />
          </SlipBody>
        </Slip>
      </div>
    </WatchingContext.Provider>
  )
}

function NameMenu({
  name,
  open,
  setOpen,
  active,
  children,
}: {
  name: string
  open: boolean
  setOpen: (open: boolean) => void
  active: boolean
  children: ReactNode
}) {
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const outside = (e: PointerEvent) => {
      if (!box.current?.contains(e.target as Node)) setOpen(false)
    }
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('keydown', key)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('keydown', key)
    }
  }, [open, setOpen])

  return (
    <div ref={box} className={styles.you}>
      <button
        type="button"
        className={
          active ? `${styles.link} ${styles.youButton} ${styles.active}` : `${styles.link} ${styles.youButton}`
        }
        aria-expanded={open}
        aria-haspopup="true"
        onClick={() => setOpen(!open)}
      >
        {name}
        <svg width="10" height="6" viewBox="0 0 10 6" aria-hidden="true">
          <path d="M1 1l4 4 4-4" fill="none" stroke="currentColor" strokeWidth="1.6" />
        </svg>
      </button>
      {open && <div className={styles.menu}>{children}</div>}
    </div>
  )
}

function YouLinks({
  me,
  profile,
  choose,
  onPick,
}: {
  me: Me
  profile: Me['profiles'][number]
  choose: (id: number) => void
  onPick: () => void
}) {
  const queries = useQueryClient()
  const navigate = useNavigate()
  const signOut = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST('/v1/auth/sign-out')
      if (error) throw error
    },
    onSuccess: () => {
      queries.setQueryData(['me'], null)
      navigate({ to: '/sign-in' })
    },
  })
  const params = { username: profile.username }
  const year = String(new Date().getFullYear())
  const others = me.profiles.filter((p) => p.id !== profile.id)

  return (
    <div className={styles.youLinks}>
      <ul className={styles.moreLinks}>
        <li>
          <Link to="/@{$username}" params={params} onClick={onPick}>
            Your profile
          </Link>
        </li>
        <li>
          <Link to="/@{$username}/history" params={params} onClick={onPick}>
            History
          </Link>
        </li>
        <li>
          <Link to="/@{$username}/$year" params={{ ...params, year }} onClick={onPick}>
            {year} so far
          </Link>
        </li>
        <li>
          <Link to="/account" onClick={onPick}>
            Account
          </Link>
        </li>
      </ul>
      {others.length > 0 && (
        <div className={styles.watchingAs}>
          <span className={styles.faint}>Watch as someone else</span>
          <ul className={styles.profiles}>
            {others.map((p) => (
              <li key={p.id}>
                <button
                  type="button"
                  onClick={() => {
                    choose(p.id)
                    onPick()
                  }}
                >
                  {p.name}
                </button>
              </li>
            ))}
          </ul>
        </div>
      )}
      <button type="button" className={styles.signOut} onClick={() => signOut.mutate()} aria-busy={signOut.isPending}>
        Sign out
      </button>
      {signOut.isError && <p className={styles.error}>{problemMessage(signOut.error)}</p>}
    </div>
  )
}
