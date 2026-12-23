import { expect, test } from 'vitest'
import { reopening } from './signups'

const at = (day: number, hour: number, minute: number) => new Date(2027, 0, day, hour, minute)

test('says when sign-ups reopen', () => {
  expect(reopening(at(5, 21, 30).toISOString(), at(5, 9, 0))).toBe('at 21:30')
  expect(reopening(at(6, 8, 5).toISOString(), at(5, 9, 0))).toBe('at 08:05 tomorrow')
  expect(reopening(undefined)).toBe('within a day')
})
