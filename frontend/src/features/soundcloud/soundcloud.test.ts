import { describe, expect, test } from 'vitest'
import { soundCloudPermalinkKey, type SoundCloudItem } from '../../shared/api'
import { flattenSoundCloudResults } from './useSoundCloudSearch'

const item = (url: string): SoundCloudItem => ({
  id: url, title: 'Track', artist: 'Artist', uploader: 'Artist', verified: false,
  url, duration: 123, track_count: 1,
})

describe('SoundCloud search results', () => {
  test('keeps pages in order and removes repeated permalinks', () => {
    const result = flattenSoundCloudResults([
      { ok: true, data: { groups: [{ type: 'track', items: [item('https://soundcloud.com/a/one'), item('https://soundcloud.com/a/two')] }] } },
      { ok: true, data: { groups: [{ type: 'track', items: [item('https://soundcloud.com/a/two'), item('https://soundcloud.com/a/three')] }] } },
    ], 'track')
    expect(result.items.map((entry) => entry.url)).toEqual([
      'https://soundcloud.com/a/one', 'https://soundcloud.com/a/two', 'https://soundcloud.com/a/three',
    ])
  })

  test('keeps a group error alongside usable results', () => {
    const result = flattenSoundCloudResults([
      { ok: true, data: { groups: [{ type: 'album', items: [item('https://soundcloud.com/a/sets/one')], error: 'Следующая страница недоступна' }] } },
    ], 'album')
    expect(result.items).toHaveLength(1)
    expect(result.groupError).toBe('Следующая страница недоступна')
  })
})

test('SoundCloud sharing parameters and host variants identify one permalink', () => {
  expect(soundCloudPermalinkKey('https://www.soundcloud.com/a/one?in=a/set')).toBe('soundcloud.com/a/one')
  expect(soundCloudPermalinkKey('https://soundcloud.com/a/one/')).toBe('soundcloud.com/a/one')
  expect(soundCloudPermalinkKey('https://deezer.com/a/one')).toBe('')
})
