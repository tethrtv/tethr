import { describe, expect, it } from 'vitest'
import { startsFrom } from './pages/NewList'

const ref = { type: 'movie' as const, ids: { tethr: 1 } }

describe('startsFrom', () => {
  it('offers studios, the type and up to three genres', () => {
    const starts = startsFrom({
      ref,
      name: 'Toy Story',
      type: 'movie',
      facts: {
        studios: [{ wikidata: 'Q127552', name: 'Pixar' }],
        type_flags: ['animated'],
        genres: ['comedy', 'family', 'adventure', 'fantasy'],
      },
    })
    expect(starts.map((s) => s.label)).toEqual([
      'Everything from Pixar',
      'Animated films',
      'Comedy films',
      'Family films',
      'Adventure films',
    ])
    expect(starts[1].search).toEqual({ kind: 'movie', type: 'animated' })
  })

  it('says anime rather than animated, and uses networks for shows', () => {
    const starts = startsFrom({
      ref: { type: 'show', ids: { tethr: 2 } },
      name: 'Frieren',
      type: 'show',
      facts: { networks: [{ wikidata: 'Q1', name: 'Nippon TV' }], type_flags: ['animated', 'anime'] },
    })
    expect(starts.map((s) => s.label)).toEqual(['Everything on Nippon TV', 'Anime'])
  })

  it('offers nothing when Wikidata says nothing', () => {
    expect(startsFrom({ ref, name: 'Unknown', type: 'movie' })).toEqual([])
  })
})
