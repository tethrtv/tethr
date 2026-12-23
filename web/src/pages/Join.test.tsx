import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, expect, test, vi } from 'vitest'

type SignUps = { status: 'open' | 'full' | 'invite_only'; invites: boolean; reopens_at?: string }
let signUps: SignUps = { status: 'open', invites: true }
let search: { invite?: string } = {}

vi.mock('../api/client', () => ({
  api: { GET: vi.fn(async () => ({ data: undefined })), POST: vi.fn() },
  problemMessage: () => 'problem',
}))
vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => vi.fn(),
  useSearch: () => search,
  Link: ({ to, children }: { to: string; children: ReactNode }) => <a href={to}>{children}</a>,
}))
vi.mock('../signups', async (original) => ({
  ...(await original<typeof import('../signups')>()),
  useSignUps: () => ({ data: signUps }),
}))

const { Join } = await import('./Join')

const show = () =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <Join />
    </QueryClientProvider>,
  )

afterEach(() => {
  cleanup()
  signUps = { status: 'open', invites: true }
  search = {}
})

test('anyone can fill in the form while there are places, with no invite asked for', () => {
  show()
  expect(screen.getByLabelText('Your name')).toBeTruthy()
  expect(screen.queryByLabelText('Invite code')).toBeNull()
})

test('a full day shows when sign-ups reopen in place of the form', () => {
  const reopens = new Date(Date.now() + 3 * 60 * 60 * 1000)
  signUps = { status: 'full', invites: true, reopens_at: reopens.toISOString() }
  show()
  expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('Today’s places have gone')
  const time = reopens.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
  expect(screen.getByText(/Sign-ups open again/).textContent).toContain(`at ${time}`)
  expect(screen.queryByLabelText('Your name')).toBeNull()

  act(() => screen.getByRole('button', { name: 'I have an invite' }).click())
  expect(screen.getByLabelText('Your name')).toBeTruthy()
  expect(screen.getByLabelText('Invite code')).toBeTruthy()
})

test('an invite link goes straight to the form on a full day', () => {
  signUps = { status: 'full', invites: true, reopens_at: new Date().toISOString() }
  search = { invite: 'ABCD-EFGH' }
  show()
  expect((screen.getByLabelText('Invite code') as HTMLInputElement).value).toBe('ABCD-EFGH')
})

test('asks for an invite while sign-ups are invite-only', () => {
  signUps = { status: 'invite_only', invites: true }
  show()
  expect(screen.getByLabelText('Invite code')).toBeTruthy()
  expect(screen.getByText('You need an invite to sign up here.')).toBeTruthy()
})
