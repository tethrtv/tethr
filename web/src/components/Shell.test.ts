import { describe, expect, it } from 'vitest'
import { section } from './Shell'

describe('section', () => {
  it.each([
    ['/', '/'],
    ['/up-next', '/up-next'],
    ['/lists', '/lists'],
    ['/watchlist', '/lists'],
    ['/lists/browse', '/lists'],
    ['/@sam/lists/friday-films', '/lists'],
    ['/@nathan/lists/mine', '/lists'],
    ['/@nathan', 'you'],
    ['/@nathan/history', 'you'],
    ['/@nathan/2026', 'you'],
    ['/account', 'you'],
    ['/account/apps', 'you'],
    ['/media-servers', 'you'],
    ['/@nathaniel', '/@nathaniel'],
    ['/@sam', '/@sam'],
  ])('%s is %s', (path, want) => {
    expect(section(path, 'nathan')).toBe(want)
  })
})
