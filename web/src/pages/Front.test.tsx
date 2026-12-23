import { act, cleanup, render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'

vi.mock('@tanstack/react-router', () => ({
  Link: ({ to, children, className }: { to: string; children: ReactNode; className?: string }) => (
    <a href={to} className={className}>
      {children}
    </a>
  ),
}))

type SignUps = { status: 'open' | 'full' | 'invite_only'; invites: boolean; reopens_at?: string }
let signUps: SignUps | undefined

vi.mock('../signups', async (original) => ({
  ...(await original<typeof import('../signups')>()),
  useSignUps: () => ({ data: signUps }),
}))
vi.mock('../tmdb', async (original) => ({
  ...(await original<typeof import('../tmdb')>()),
  useDetails: (_kind: string, id: number) => ({ poster: `/${id}.jpg` }),
}))

const { FrontPage } = await import('./Front')

const reducedMotion = (reduce: boolean) => {
  window.matchMedia = ((query: string) => ({ matches: reduce, media: query })) as unknown as typeof window.matchMedia
}

const chosen = () => screen.getByRole('tab', { selected: true }).textContent

beforeEach(() => {
  vi.useFakeTimers()
  reducedMotion(false)
  signUps = { status: 'open', invites: true }
})

afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

test('offers signing up, signing in and joining with an invite', () => {
  render(<FrontPage />)
  expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('Press play. Tethr writes it down.')
  expect(screen.getAllByRole('link', { name: 'Sign up' })[0].getAttribute('href')).toBe('/join')
  expect(screen.getAllByRole('link', { name: 'Sign in' })[0].getAttribute('href')).toBe('/sign-in')
  expect(screen.getByRole('link', { name: 'I have an invite' }).getAttribute('href')).toBe('/join')
})

test('starts on Up next and shows a channel when it is picked', () => {
  render(<FrontPage />)
  expect(chosen()).toBe('1Up next')
  expect(screen.getByRole('tabpanel').textContent).toContain('Severance')

  act(() => screen.getByRole('tab', { name: /Library/ }).click())
  expect(chosen()).toBe('5Library')
  expect(screen.getByRole('tabpanel').textContent).toContain('Jaws')
  expect(screen.getByRole('tabpanel').textContent).not.toContain('Severance')
})

test('shows a poster for each show on Up next, and says where they come from', () => {
  const { container } = render(<FrontPage />)
  const posters = [...screen.getByRole('tabpanel').querySelectorAll('img')].map((img) => img.getAttribute('src'))
  expect(posters).toHaveLength(4)
  expect(posters[0]).toBe('https://image.tmdb.org/t/p/w185/95396.jpg')
  expect(container.querySelector('footer')?.textContent).toContain('Posters from TMDB')
})

test('says when sign-ups reopen on a full day, and still takes an invite', () => {
  const reopens = new Date(Date.now() + 3 * 60 * 60 * 1000)
  signUps = { status: 'full', invites: true, reopens_at: reopens.toISOString() }
  render(<FrontPage />)
  expect(screen.queryByRole('link', { name: 'Sign up' })).toBeNull()
  const time = reopens.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
  expect(screen.getByText(/Today’s places have gone/).textContent).toContain(`Sign-ups open again at ${time}`)
  expect(screen.getAllByRole('link', { name: 'I have an invite' })).toHaveLength(2)
  expect(screen.getAllByRole('link', { name: 'Sign in' })[0].getAttribute('href')).toBe('/sign-in')
})

test('leaves invites out where they do nothing', () => {
  signUps = { status: 'open', invites: false }
  render(<FrontPage />)
  expect(screen.queryByRole('link', { name: 'I have an invite' })).toBeNull()
  expect(screen.getAllByRole('link', { name: 'Sign up' })[0].getAttribute('href')).toBe('/join')
})

test('goes through each channel in turn by itself, slowly, then rests on Up next', () => {
  render(<FrontPage />)
  act(() => vi.advanceTimersByTime(5000))
  expect(chosen()).toBe('1Up next')
  for (const next of ['2Coming up', '3History', '4Stats', '5Library', '1Up next']) {
    act(() => vi.advanceTimersByTime(7000))
    expect(chosen()).toBe(next)
  }
  act(() => vi.advanceTimersByTime(60_000))
  expect(chosen()).toBe('1Up next')
})

test('picking a channel stops it changing by itself', () => {
  render(<FrontPage />)
  act(() => screen.getByRole('tab', { name: /Coming up/ }).click())
  act(() => vi.advanceTimersByTime(60_000))
  expect(chosen()).toBe('2Coming up')
})

test('the knob on the telly moves to the next channel and round again', () => {
  render(<FrontPage />)
  const knob = screen.getByRole('button', { name: 'Change the channel' })
  act(() => knob.click())
  expect(chosen()).toBe('2Coming up')
  act(() => vi.advanceTimersByTime(60_000))
  expect(chosen()).toBe('2Coming up')
  for (let i = 0; i < 4; i++) act(() => knob.click())
  expect(chosen()).toBe('1Up next')
})

test('stays on Up next for someone who asked for less motion', () => {
  reducedMotion(true)
  render(<FrontPage />)
  act(() => vi.advanceTimersByTime(60_000))
  expect(chosen()).toBe('1Up next')
})
