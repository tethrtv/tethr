import { expect, test } from 'vitest'
import {
  band,
  caseOf,
  type Entry,
  formatName,
  mainCopy,
  played,
  seasonsLine,
  spineInk,
  stickers,
  striped,
} from './library'

const copy = (c: Partial<Entry['copies'][number]>): Entry['copies'][number] => ({
  id: 1,
  media_type: 'dvd',
  source: 'hand',
  added_at: '2026-11-27T12:00:00Z',
  ...c,
})

test('cases follow the real format', () => {
  expect(caseOf({ media_type: 'bluray', resolution: 'uhd_4k' })).toBe('uhd')
  expect(band({ media_type: 'bluray', resolution: 'uhd_4k' })).toBe('4K UHD')
  expect(caseOf({ media_type: 'betamax' })).toBe('tape')
  expect(caseOf({ media_type: 'digital', resolution: 'uhd_4k' })).toBe('digital')
  expect(formatName(copy({ media_type: 'digital', source: 'server' }))).toBe('On your server')
  expect(formatName({ media_type: 'bluray', resolution: 'uhd_4k' })).toBe('4K Ultra HD Blu-ray')
})

test('stickers are loud only for what a shop would shout about', () => {
  expect(
    stickers({
      media_type: 'bluray',
      resolution: 'uhd_4k',
      hdr: 'dolby_vision',
      audio: 'dolby_atmos',
      audio_channels: '7.1.4',
    }),
  ).toEqual([
    { text: '4K', loud: true },
    { text: 'DV', loud: true },
    { text: 'ATMOS', loud: true },
    { text: '7.1.4', loud: false },
  ])
  expect(stickers({ media_type: 'digital', resolution: 'hd_1080p', audio_channels: '2.0' })).toEqual([
    { text: '1080p', loud: false },
  ])
})

test('the main copy is the best physical one', () => {
  expect(mainCopy([copy({ id: 1, media_type: 'digital' }), copy({ id: 2, media_type: 'vhs' })]).id).toBe(2)
})

test('seasons read as a box set', () => {
  const entry = (seasons: Entry['seasons']): Entry => ({
    item: { type: 'show', title: { ids: {}, slug: 't-1' } } as Entry['item'],
    added_at: '',
    plays: 0,
    copies: [],
    seasons,
  })
  expect(
    seasonsLine(
      entry([
        { number: 1, whole: true, have: 8, of: 8 },
        { number: 2, whole: true, have: 9, of: 9 },
      ]),
    ),
  ).toBe('The whole series')
  expect(
    seasonsLine(
      entry([
        { number: 1, whole: true, have: 8, of: 8 },
        { number: 2, whole: true, have: 9, of: 9 },
        { number: 3, whole: true, have: 9, of: 9 },
        { number: 4, whole: false, have: 0, of: 10 },
      ]),
    ),
  ).toBe('Seasons 1 to 3')
  expect(
    seasonsLine(
      entry([
        { number: 1, whole: true, have: 2, of: 2 },
        { number: 2, whole: false, have: 1, of: 2 },
      ]),
    ),
  ).toBe('Seasons 1, 2 (season 2: 1 of 2 episodes)')
  expect(
    seasonsLine(
      entry([
        { number: 0, whole: true, have: 3, of: 3 },
        { number: 1, whole: false, have: 0, of: 8 },
      ]),
    ),
  ).toBe('Specials')
  expect(
    seasonsLine(
      entry([
        { number: 0, whole: false, have: 1, of: 3 },
        { number: 1, whole: true, have: 8, of: 8 },
        { number: 2, whole: false, have: 0, of: 9 },
      ]),
    ),
  ).toBe('Season 1 and specials (specials: 1 of 3 episodes)')
})

test('played reads like a person', () => {
  const base = { item: {} as Entry['item'], added_at: '', copies: [] }
  expect(played({ ...base, plays: 0 })).toBe('Never played')
  expect(played({ ...base, plays: 3 })).toBe('Watched 3 times')
  expect(played({ ...base, plays: 0, paused: 38.4 })).toBe('Stopped at 38%')
})

test('spines take their ink from the title’s strongest genre', () => {
  expect(spineInk(4, ['horror', 'comedy'])).toBe(spineInk(4, ['horror']))
  expect(spineInk(4, ['comedy', 'horror'])).not.toBe(spineInk(4, ['horror']))
  expect(spineInk(4, ['soap'])).toBe(spineInk(4, []))
  expect(striped(1986)).toBe(true)
  expect(striped(2003)).toBe(false)
  expect(striped(undefined)).toBe(false)
})
