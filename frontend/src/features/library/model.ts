import type { TrackTags } from '../../shared/api'

export const EDIT_FIELDS = ['title', 'artist', 'album', 'album_artist', 'genre', 'year', 'track_number', 'track_total', 'disc_number', 'disc_total'] as const
export type EditField = (typeof EDIT_FIELDS)[number]
export const TEXT_FIELDS: readonly EditField[] = ['title', 'artist', 'album', 'album_artist', 'genre']

export const FIELD_LABELS: Record<EditField, string> = {
  title: 'Название', artist: 'Исполнитель', album: 'Альбом', album_artist: 'Исполнитель альбома',
  genre: 'Жанр', year: 'Год', track_number: 'Трек №', track_total: 'Всего треков',
  disc_number: 'Диск №', disc_total: 'Всего дисков',
}

export function trackChanged(original: TrackTags, draft: TrackTags): boolean {
  return EDIT_FIELDS.some((field) => (original[field] ?? '') !== (draft[field] ?? ''))
}

export function fieldDisplay(value: string | number | undefined): string {
  return value == null ? '' : String(value).replaceAll('\x00', ' \\ ')
}

export function parseField(field: EditField, input: string): string | number {
  if (['year', 'track_number', 'track_total', 'disc_number', 'disc_total'].includes(field)) {
    const number = Number(input)
    return Number.isFinite(number) ? Math.max(0, Math.trunc(number)) : 0
  }
  if (field === 'artist' || field === 'album_artist' || field === 'genre') {
    return input.split('\\').map((part) => part.trim()).filter(Boolean).join('\x00')
  }
  return input
}

export function selectedValue(tracks: TrackTags[], field: EditField): string {
  if (!tracks.length) return ''
  const first = fieldDisplay(tracks[0][field])
  return tracks.every((track) => fieldDisplay(track[field]) === first) ? first : ''
}

export function hasMixedValues(tracks: TrackTags[], field: EditField): boolean {
  return tracks.length > 1 && tracks.some((track) => fieldDisplay(track[field]) !== fieldDisplay(tracks[0][field]))
}

export function replaceInSelection(tracks: TrackTags[], field: EditField, pattern: string, replacement: string, useRegex: boolean): TrackTags[] {
  if (!pattern || !TEXT_FIELDS.includes(field)) return tracks
  const expression = new RegExp(useRegex ? pattern : pattern.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'gu')
  return tracks.map((track) => ({ ...track, [field]: String(track[field] ?? '').replace(expression, replacement) }))
}

export function changeCase(tracks: TrackTags[], field: EditField, mode: 'upper' | 'lower' | 'title'): TrackTags[] {
  if (!TEXT_FIELDS.includes(field)) return tracks
  return tracks.map((track) => {
    const text = String(track[field] ?? '')
    const value = mode === 'upper' ? text.toLocaleUpperCase() : mode === 'lower' ? text.toLocaleLowerCase() : text.toLocaleLowerCase().replace(/(^|\s)\S/gu, (match) => match.toLocaleUpperCase())
    return { ...track, [field]: value }
  })
}

export function fileNameFromTags(track: TrackTags, pattern: string): string {
  const values: Record<string, string> = {
    title: fieldDisplay(track.title), artist: fieldDisplay(track.artist), album: fieldDisplay(track.album),
    track: String(track.track_number ?? 0).padStart(2, '0'), disc: String(track.disc_number ?? 1),
  }
  const expanded = pattern.replace(/\{(title|artist|album|track|disc)\}/g, (_, field: string) => values[field])
  const name = Array.from(expanded.replace(/[\\/:*?"<>|]/g, '_')).map((char) => char.charCodeAt(0) < 32 ? '_' : char).join('').trim()
  if (!name || name === '.mp3') return ''
  return name.toLowerCase().endsWith('.mp3') ? name : `${name}.mp3`
}

export function cleanTrackMetadata(track: TrackTags): TrackTags {
  let title = String(track.title ?? '').trim().replace(/^(?:\d{1,3}\s*[.\-_–—]\s+)+/u, '')
  const artists = String(track.artist ?? '').split('\x00').filter(Boolean)
  const addGuests = (input: string) => {
    for (const guest of input.replaceAll('\x00', '\\').split(/[\\;]/u).map((part) => part.trim()).filter(Boolean)) {
      if (!artists.some((artist) => artist.toLocaleLowerCase() === guest.toLocaleLowerCase())) artists.push(guest)
    }
  }
  title = title.replace(/[([]\s*(?:feat\.?|ft\.?|featuring)\s+([^\])]+)[\])]/giu, (_, guests: string) => { addGuests(guests); return ' ' })
  title = title.replace(/\s+(?:feat\.?|ft\.?|featuring)\s+([^()[\]]+)$/iu, (_, guests: string) => { addGuests(guests); return '' })
  title = title.replace(/[([]\s*(?:official\s+)?(?:video|audio|visualizer|lyric\s+video|lyrics|remastered?)\s*[\])]/giu, ' ')
  title = title.replace(/\s+/gu, ' ').trim()
  return { ...track, title: title || track.title, artist: artists.join('\x00') }
}
