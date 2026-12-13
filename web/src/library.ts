import type { components } from './api/schema'

export type Copy = components['schemas']['LibraryCopy']
export type Entry = components['schemas']['LibraryEntry']
export type CopyDetails = components['schemas']['CopyDetails']
export type Media = CopyDetails['media_type']

export type Case = 'uhd' | 'bluray' | 'dvd' | 'tape' | 'digital'

const bands: Record<Media, string> = {
  digital: 'FILE',
  bluray: 'BLU-RAY',
  hddvd: 'HD DVD',
  dvd: 'DVD',
  vcd: 'VCD',
  vhs: 'VHS',
  betamax: 'BETAMAX',
  laserdisc: 'LASERDISC',
}

const names: Record<Media, string> = {
  digital: 'Digital',
  bluray: 'Blu-ray',
  hddvd: 'HD DVD',
  dvd: 'DVD',
  vcd: 'Video CD',
  vhs: 'VHS',
  betamax: 'Betamax',
  laserdisc: 'LaserDisc',
}

export const formats: { value: Media; label: string }[] = [
  { value: 'bluray', label: 'Blu-ray' },
  { value: 'dvd', label: 'DVD' },
  { value: 'vhs', label: 'VHS' },
  { value: 'digital', label: 'Digital' },
  { value: 'hddvd', label: 'HD DVD' },
  { value: 'laserdisc', label: 'LaserDisc' },
  { value: 'betamax', label: 'Betamax' },
  { value: 'vcd', label: 'Video CD' },
]

const uhd = (c: CopyDetails) => c.resolution === 'uhd_4k'

export const caseOf = (c: CopyDetails): Case =>
  c.media_type === 'digital'
    ? 'digital'
    : c.media_type === 'vhs' || c.media_type === 'betamax'
      ? 'tape'
      : uhd(c) && c.media_type === 'bluray'
        ? 'uhd'
        : c.media_type === 'bluray' || c.media_type === 'hddvd'
          ? 'bluray'
          : 'dvd'

export const band = (c: CopyDetails) => (caseOf(c) === 'uhd' ? '4K UHD' : bands[c.media_type])

export function formatName(c: Copy | CopyDetails) {
  if (c.media_type === 'digital') return 'source' in c && c.source === 'server' ? 'On your server' : 'Digital'
  if (caseOf(c) === 'uhd') return '4K Ultra HD Blu-ray'
  return names[c.media_type]
}

export function copyNoun(c: Copy | CopyDetails) {
  if (c.media_type !== 'digital') return formatName(c)
  return 'source' in c && c.source === 'server' ? 'server copy' : 'digital copy'
}

const hdr: Record<NonNullable<CopyDetails['hdr']>, string> = {
  dolby_vision: 'DV',
  hdr10: 'HDR10',
  hdr10_plus: 'HDR10+',
  hlg: 'HLG',
}

const audio: Partial<Record<NonNullable<CopyDetails['audio']>, string>> = {
  dolby_atmos: 'ATMOS',
  dolby_digital_plus_atmos: 'ATMOS',
  dts_x: 'DTS:X',
  auro_3d: 'AURO-3D',
  dolby_truehd: 'TRUEHD',
  dts_ma: 'DTS-HD MA',
}

export type Sticker = { text: string; loud: boolean }

export function stickers(c: CopyDetails): Sticker[] {
  const out: Sticker[] = []
  if (uhd(c)) out.push({ text: '4K', loud: true })
  else if (c.resolution) out.push({ text: c.resolution.slice(3).replace('_', ''), loud: false })
  if (c.hdr) out.push({ text: hdr[c.hdr], loud: true })
  const a = c.audio && audio[c.audio]
  if (a) out.push({ text: a, loud: a === 'ATMOS' || a === 'DTS:X' || a === 'AURO-3D' })
  if (c['3d']) out.push({ text: '3D', loud: true })
  if (c.audio_channels && c.audio_channels !== '2.0') out.push({ text: c.audio_channels, loud: false })
  return out
}

export function mainCopy(copies: Copy[]) {
  const order: Case[] = ['uhd', 'bluray', 'dvd', 'tape', 'digital']
  return [...copies].sort((a, b) => order.indexOf(caseOf(a)) - order.indexOf(caseOf(b)))[0]
}

export function seasonsLine(e: Entry) {
  const seasons = e.seasons ?? []
  const owned = seasons.filter((s) => s.have > 0 || s.whole)
  if (!owned.length) return undefined
  if (owned.length === seasons.length && owned.every((s) => s.whole || s.have === s.of)) return 'The whole series'
  const numbers = owned.map((s) => s.number).filter((n) => n > 0)
  const runs: string[] = []
  for (let i = 0; i < numbers.length; i++) {
    let j = i
    while (j + 1 < numbers.length && numbers[j + 1] === numbers[j] + 1) j++
    runs.push(
      j > i + 1 ? `${numbers[i]} to ${numbers[j]}` : j === i + 1 ? `${numbers[i]}, ${numbers[j]}` : `${numbers[i]}`,
    )
    i = j
  }
  const specials = owned.some((s) => s.number === 0)
  const seasonsPart = runs.length ? `${numbers.length === 1 ? 'Season' : 'Seasons'} ${runs.join(', ')}` : ''
  const label = specials ? (seasonsPart ? `${seasonsPart} and specials` : 'Specials') : seasonsPart
  const partial = owned.find((s) => !s.whole && s.of > 0 && s.have < s.of)
  if (!partial) return label
  const which = partial.number ? `season ${partial.number}` : 'specials'
  return `${label} (${which}: ${partial.have} of ${partial.of} episodes)`
}

export function played(e: Entry) {
  if (e.paused !== undefined) return `Stopped at ${Math.round(e.paused)}%`
  if (!e.plays) return 'Never played'
  return e.plays === 1 ? 'Watched once' : `Watched ${e.plays} times`
}

const genreInks: Record<string, string[]> = {
  horror: ['#4a1416', '#2c1515', '#6a2418', '#3a1a2a'],
  'science-fiction': ['#163a4a', '#1f2f52', '#0f4a44', '#2a2a5a'],
  kids: ['#2d6696', '#a8452a', '#3d7638', '#8a6a14'],
  family: ['#2d6696', '#a8452a', '#3d7638', '#8a6a14'],
  comedy: ['#8a5a14', '#a0461e', '#5e6a1c', '#7a3a52'],
  documentary: ['#4a5246', '#3e4a44', '#56564c', '#44505a'],
  history: ['#4a5246', '#56564c', '#5a4a3a'],
  biography: ['#4a5246', '#56564c', '#44505a'],
  romance: ['#6a2a3e', '#7a3448', '#5a2a4a'],
  crime: ['#1f2a2a', '#2a2a33', '#3a3226', '#2a3a3a'],
  thriller: ['#1f2a2a', '#2a2a33', '#3a3226', '#302a3a'],
  mystery: ['#1f2a2a', '#2a2a3a', '#2a3a3a'],
  fantasy: ['#2a4a3a', '#4a3a6a', '#3a5a4a'],
  war: ['#4a4a2a', '#5a3a1a', '#3a4030'],
  western: ['#6a3020', '#5a3a1a', '#7a4a20'],
  action: ['#5a3a1a', '#6a3020', '#3a3a40', '#4a2a2a'],
  adventure: ['#2f5a3a', '#5a3a1a', '#2a4a5a'],
  music: ['#5a2a5a', '#3d2f55', '#2a4a5a'],
  drama: ['#3d2f55', '#55303f', '#2f3a55', '#3a4a3a'],
}
const inks = ['#2f4a3a', '#5a2f2a', '#283b5a', '#5a4a24', '#3d2f55', '#24504f', '#55303f', '#3a3a36']

export function spineInk(id: number, genres: string[] = []) {
  const family = genres.map((g) => genreInks[g]).find(Boolean) ?? inks
  return family[id % family.length]
}

export const striped = (year?: number) => !!year && year >= 1975 && year < 2000

const rank = (c: CopyDetails) => {
  switch (c.resolution) {
    case 'uhd_4k':
      return 5
    case 'hd_1080p':
    case 'hd_1080i':
      return 4
    case 'hd_720p':
      return 3
  }
  if (c.resolution) return 2
  return c.media_type === 'bluray' || c.media_type === 'hddvd'
    ? 4
    : c.media_type === 'vhs' || c.media_type === 'betamax'
      ? 1
      : 2
}

export function bestCopy(copies: Copy[]) {
  if (copies.length < 2) return undefined
  const sorted = [...copies].sort((a, b) => rank(b) - rank(a))
  const best = sorted[0]
  const worst = sorted[sorted.length - 1]
  return rank(best) > rank(worst) ? best : undefined
}

export function watchedWords(w: { plays: number; paused?: number }) {
  if (w.paused !== undefined) return `stopped at ${Math.round(w.paused)}%`
  if (!w.plays) return 'not watched'
  return w.plays === 1 ? 'watched once' : `watched ${w.plays} times`
}
