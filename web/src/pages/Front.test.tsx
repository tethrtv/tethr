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

const { FrontPage } = await import('./Front')

const reducedMotion = (reduce: boolean) => {
  window.matchMedia = ((query: string) => ({ matches: reduce, media: query })) as unknown as typeof window.matchMedia
}

const chosen = () => screen.getByRole('tab', { selected: true }).textContent

beforeEach(() => {
  vi.useFakeTimers()
  reducedMotion(false)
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
  expect(screen.getByRole('tabpanel').textContent).toContain('Paddington 2')
  expect(screen.getByRole('tabpanel').textContent).not.toContain('Severance')
})

test('changes the channel by itself twice, then stops', () => {
  render(<FrontPage />)
  act(() => vi.advanceTimersByTime(3200))
  expect(chosen()).toBe('4Stats')
  act(() => vi.advanceTimersByTime(3200))
  expect(chosen()).toBe('5Library')
  act(() => vi.advanceTimersByTime(60_000))
  expect(chosen()).toBe('5Library')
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
