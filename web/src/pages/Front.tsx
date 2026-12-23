import { Link } from '@tanstack/react-router'
import { type CSSProperties, type ReactNode, useEffect, useRef, useState } from 'react'
import buttons from '../components/Button.module.css'
import { Cover } from '../components/Cover'
import { Mark } from '../components/Mark'
import { ChannelTelly } from '../components/Telly'
import { ep } from '../format'
import { reopening, useSignUps } from '../signups'
import { useDetails } from '../tmdb'
import styles from './Front.module.css'

const day = (offset: number) => {
  const d = new Date()
  d.setDate(d.getDate() + offset)
  return d.toLocaleDateString('en-GB', { weekday: 'short', day: 'numeric', month: 'short' })
}

const year = new Date().getFullYear()

const upNext = [
  { id: 95396, name: 'Severance', episode: ep(2, 7), seen: 6, total: 10 },
  { id: 125935, name: 'Abbott Elementary', episode: ep(4, 9), seen: 8, total: 22 },
  { id: 83867, name: 'Andor', episode: ep(2, 4), seen: 3, total: 12 },
  { id: 136315, name: 'The Bear', episode: ep(3, 1), seen: 0, total: 10 },
]

const upcoming = [
  { in: 0, time: '21:00', name: 'Abbott Elementary', episode: ep(4, 9) },
  { in: 3, time: '02:00', name: 'Andor', episode: ep(2, 5) },
  { in: 9, time: '20:00', name: 'The White Lotus', episode: ep(4, 1), fresh: true },
  { in: 12, time: '08:00', name: 'Severance', episode: ep(2, 8) },
]

const history = [
  { ago: 1, name: 'Dune: Part Two', detail: 'Film, 2024', how: 'Played in an app' },
  { ago: 2, name: 'Severance', detail: ep(2, 6), how: 'Played in an app' },
  { ago: 2, name: 'Severance', detail: ep(2, 5), how: 'Played in an app' },
  { ago: 3, name: 'Fargo', detail: 'Film, 1996', how: 'Played in an app' },
  { ago: 4, name: 'Abbott Elementary', detail: ep(4, 8), how: 'Added by hand' },
]

const genres = [
  { name: 'Drama', plays: 96 },
  { name: 'Comedy', plays: 71 },
  { name: 'Documentary', plays: 34 },
  { name: 'Science fiction', plays: 29 },
  { name: 'Crime', plays: 22 },
]

const spines = [
  { name: 'Alien', ink: '#23312c', height: 190 },
  { name: 'Arrival', ink: '#7a4a1e', height: 176 },
  { name: 'Breaking Bad', ink: '#2c2c36', height: 190, box: true },
  { name: 'Fargo', ink: '#1d3557', height: 160 },
  { name: 'Goodfellas', ink: '#8a2f2a', height: 176 },
  { name: 'Heat', ink: '#4f5d2f', height: 160 },
  { name: 'Jaws', ink: '#b0532a', height: 176 },
  { name: 'Moonlight', ink: '#1b1b1b', height: 160 },
  { name: 'Parasite', ink: '#5c3d52', height: 176 },
  { name: 'Pulp Fiction', ink: '#6b5a1e', height: 160 },
  { name: 'Spirited Away', ink: '#2f6d6a', height: 190 },
  { name: 'The Thing', ink: '#3a4a5c', height: 176 },
  { name: 'The Wire', ink: '#14506e', height: 176, box: true },
  { name: 'Zodiac', ink: '#3d3a2a', height: 190 },
]

function Poster({ id, name, colour }: { id: number; name: string; colour: number }) {
  return <Cover id={colour} name={name} poster={useDetails('show', id)?.poster} />
}

function UpNext() {
  return (
    <ul className={`${styles.table} ${styles.upNext}`}>
      {upNext.map((row, i) => (
        <li key={row.name}>
          <Poster id={row.id} name={row.name} colour={i + 2} />
          <span>
            <strong>{row.name}</strong>
            <span className={styles.sub}>{row.episode}</span>
          </span>
          <span>
            <span
              className={styles.tally}
              role="img"
              aria-label={`${row.seen} of ${row.total} watched`}
              style={{ '--seen': row.seen, '--total': row.total } as CSSProperties}
            >
              <i />
              <b />
            </span>
            <span className={styles.sub}>{row.total - row.seen} to go</span>
          </span>
        </li>
      ))}
    </ul>
  )
}

function Upcoming() {
  return (
    <ul className={`${styles.table} ${styles.upcoming}`}>
      {upcoming.map((row) => (
        <li key={row.name}>
          <span className={styles.slot}>{row.in === 0 ? 'Today' : day(row.in)}</span>
          <span className={styles.slot}>{row.time}</span>
          <span>
            <strong>{row.name}</strong> <span className={styles.aside}>{row.episode}</span>
          </span>
          {row.fresh && <span className={styles.sticker}>New season</span>}
        </li>
      ))}
    </ul>
  )
}

function History() {
  return (
    <ul className={`${styles.table} ${styles.history}`}>
      {history.map((row) => (
        <li key={`${row.name} ${row.detail}`}>
          <span className={styles.slot}>{day(-row.ago)}</span>
          <span>
            <strong>{row.name}</strong> <span className={styles.aside}>{row.detail}</span>
          </span>
          <span className={styles.aside}>{row.how}</span>
        </li>
      ))}
    </ul>
  )
}

function Stats() {
  return (
    <>
      <p className={styles.total}>
        <b>418</b> hours in {year} so far, across <b>236</b> episodes and <b>61</b> films.
      </p>
      <ul className={`${styles.table} ${styles.bars}`}>
        {genres.map((g) => (
          <li key={g.name}>
            <span>{g.name}</span>
            <span className={styles.bar} style={{ width: `${(g.plays / genres[0].plays) * 100}%` }} />
            <span className={styles.slot}>{g.plays}</span>
          </li>
        ))}
      </ul>
    </>
  )
}

function Library() {
  return (
    <>
      <div className={styles.shelf}>
        {spines.map((s) => (
          <span
            key={s.name}
            className={s.box ? `${styles.spine} ${styles.box}` : styles.spine}
            style={{ background: s.ink, height: s.height }}
          >
            {s.name}
          </span>
        ))}
      </div>
      <p className={styles.sub}>14 of 212 titles. Nobody in the house has played 37 of them.</p>
    </>
  )
}

const channels: { name: string; where: string; caption: string; example: () => ReactNode }[] = [
  {
    name: 'Up next',
    where: 'tethr.tv/up-next',
    caption: 'The next episode of everything you’re part-way through. Finish one in your app and it ticks itself off.',
    example: UpNext,
  },
  {
    name: 'Coming up',
    where: 'tethr.tv/up-next',
    caption:
      'New episodes of what you’re watching, with air times where they’re known. A private link puts them in your own calendar.',
    example: Upcoming,
  },
  {
    name: 'History',
    where: 'tethr.tv/@you/history',
    caption: 'Every play, by day. Rewatches count, and you can set the day you really watched something.',
    example: History,
  },
  {
    name: 'Stats',
    where: `tethr.tv/@you/${year}`,
    caption:
      'Each year and all time, by genre, decade, country and network. Pick any of them to see what’s behind the number.',
    example: Stats,
  },
  {
    name: 'Library',
    where: 'tethr.tv/library',
    caption:
      'The films and box sets your household owns, on shelves, including the ones nobody in the house has played.',
    example: Library,
  },
]

const tourPause = 7000

export function FrontPage() {
  const signUps = useSignUps().data
  const full = signUps?.status === 'full'
  const invites = signUps?.invites !== false
  const [channel, setChannel] = useState(0)
  const timers = useRef<number[]>([])

  useEffect(() => {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return
    timers.current = channels.map((_, i) =>
      window.setTimeout(() => setChannel((i + 1) % channels.length), tourPause * (i + 1)),
    )
    return () => timers.current.forEach(clearTimeout)
  }, [])

  const pick = (to: number) => {
    timers.current.forEach(clearTimeout)
    setChannel(to)
  }

  const showing = channels[channel]
  const Example = showing.example

  return (
    <div className={styles.page}>
      <header className={styles.top}>
        <span className={styles.wordmark}>
          <Mark />
          tethr
        </span>
        <nav className={styles.end}>
          {invites && (
            <Link to="/join" search={{ invite: '' }}>
              I have an invite
            </Link>
          )}
          <Link to="/sign-in">Sign in</Link>
        </nav>
      </header>

      <main className={styles.main}>
        <section className={styles.head}>
          <div>
            <h1 className={styles.title}>Press play. Tethr writes it down.</h1>
            <p className={styles.lead}>
              A diary of everything you watch, kept by the apps you already watch in. It’s{' '}
              <span className={styles.hl}>free and open source</span>, with nothing to upgrade to.
            </p>
            {full && (
              <p className={styles.full}>
                Today’s places have gone. Sign-ups open again {reopening(signUps?.reopens_at)}.
              </p>
            )}
            <div className={styles.join}>
              {full ? (
                <Link to="/join" search={{ invite: '' }} className={`${buttons.primary} ${styles.button}`}>
                  I have an invite
                </Link>
              ) : (
                <Link to="/join" className={`${buttons.primary} ${styles.button}`}>
                  Sign up
                </Link>
              )}
              <Link to="/sign-in" className={`${buttons.plain} ${styles.button}`}>
                Sign in
              </Link>
            </div>
          </div>
          <div className={styles.tv}>
            <ChannelTelly
              label={showing.name.toUpperCase()}
              channel={channel + 1}
              onKnob={() => pick((channel + 1) % channels.length)}
            />
          </div>
        </section>

        <section>
          <div className={styles.channels} role="tablist" aria-label="What Tethr shows you">
            {channels.map((c, i) => (
              <button
                key={c.name}
                type="button"
                role="tab"
                id={`channel-${i}`}
                aria-selected={i === channel}
                aria-controls="showing"
                className={i === channel ? styles.on : undefined}
                onClick={() => pick(i)}
              >
                <span className={styles.number}>{i + 1}</span>
                {c.name}
              </button>
            ))}
          </div>
          <div className={styles.showing}>
            <div
              key={channel}
              id="showing"
              role="tabpanel"
              aria-labelledby={`channel-${channel}`}
              className={styles.screen}
            >
              <Example />
            </div>
            <div key={showing.name} className={`${styles.caption} ${styles.screen}`}>
              <p>{showing.caption}</p>
              <span>{showing.where}</span>
            </div>
          </div>
        </section>

        <section>
          <h2 className={styles.sectionTitle}>Before you sign up</h2>
          <div className={styles.answers}>
            <div className={styles.answer}>
              <h3>Does it work with what I watch on?</h3>
              <div>
                <p className={styles.short}>If it’s one of these, yes, today.</p>
                <dl className={`${styles.table} ${styles.works}`}>
                  <div>
                    <dt>Zuno</dt>
                    <dd>Sign in to Tethr from Zuno’s settings.</dd>
                  </div>
                  <div>
                    <dt>Jellyfin</dt>
                    <dd>A plugin for your server, with a Tethr profile for each person on it.</dd>
                  </div>
                  <div>
                    <dt>Plex and Emby</dt>
                    <dd>
                      Paste one address into your server’s webhooks. Plex needs Plex Pass, and Emby needs Emby Premiere.
                    </dd>
                  </div>
                </dl>
                <p className={styles.rest}>
                  Any other player needs its developer to add Tethr, which is free for them to do.
                </p>
              </div>
            </div>

            <div className={styles.answer}>
              <h3>Can I bring my history?</h3>
              <div>
                <p className={styles.short}>Yes.</p>
                <p>
                  Bring it from an export file: your old tracker’s, Simkl’s or Letterboxd’s, or TV Time’s if you kept
                  one. MDBList works with your API key. Nothing is saved until you’ve checked what was found, and you
                  can undo the whole import for 30 days.
                </p>
              </div>
            </div>

            <div className={styles.answer}>
              <h3>What does it cost?</h3>
              <div>
                <p className={styles.short}>Nothing.</p>
                <p>There’s no paid tier and no ads.</p>
              </div>
            </div>

            <div className={styles.answer}>
              <h3>What if I change my mind, or Tethr closes?</h3>
              <div>
                <p className={styles.short}>Your history leaves with you.</p>
                <p>
                  You can download everything from your account page. Deleting your account removes it from Tethr, and
                  from our backups within 30 days. If Tethr ever closes, you get at least 30 days’ notice and exports
                  keep working until the end. The code is <a href="https://github.com/tethrtv">open source on GitHub</a>
                  , so anyone can run their own copy.
                </p>
              </div>
            </div>
          </div>
          <p className={styles.also}>
            Tethr is run by Ellisn Ltd, a company registered in England and Wales. Your profile starts private, and you
            choose what to show.
          </p>
        </section>
      </main>

      <footer className={styles.foot}>
        <span>
          Questions? <a href="mailto:hello@tethr.tv">hello@tethr.tv</a> ·{' '}
          <a href="https://github.com/tethrtv">GitHub</a> · <Link to="/terms">Terms</Link> ·{' '}
          <Link to="/privacy">Privacy</Link>
        </span>
        <span className={styles.credit}>
          <img
            src="https://www.themoviedb.org/assets/v4/logos/v2/blue_short-8e7b30f73a4020692ccca9c88bafe5dcb6f8a62a4c6bc55cd9ba82bb2cd95f6c.svg"
            alt="TMDB"
            height="12"
          />
          Posters from TMDB. Tethr uses the TMDB API but isn’t endorsed or certified by TMDB.
        </span>
      </footer>
    </div>
  )
}
