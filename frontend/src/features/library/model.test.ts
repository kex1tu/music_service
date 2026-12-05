import { describe, expect, it } from 'vitest'
import { changeCase, cleanTrackMetadata, fieldDisplay, fileNameFromTags, hasMixedValues, parseField, replaceInSelection, selectedValue, trackChanged } from './model'

const first = { path: 'Artist %25/01.mp3', title: 'Song (Live)', artist: 'One\x00Two', track_number: 1 }
const second = { path: 'Artist %25/02.mp3', title: 'Song Live', artist: 'Three', track_number: 2 }

describe('library tag drafts', () => {
  it('round trips multi-value display and keeps literal path unchanged', () => {
    expect(fieldDisplay(first.artist)).toBe('One \\ Two')
    expect(parseField('artist', 'One \\ Two')).toBe('One\x00Two')
    expect(trackChanged(first, { ...first, title: 'New' })).toBe(true)
    expect(trackChanged(first, { ...first })).toBe(false)
    expect(first.path).toBe('Artist %25/01.mp3')
  })

  it('does not present a mixed value as editable content', () => {
    expect(selectedValue([first, second], 'artist')).toBe('')
    expect(hasMixedValues([first, second], 'artist')).toBe(true)
    expect(selectedValue([first, { ...second, artist: first.artist }], 'artist')).toBe('One \\ Two')
  })

  it('replaces literal punctuation or regex only in selected rows', () => {
    expect(replaceInSelection([first], 'title', '(Live)', 'Studio', false)[0].title).toBe('Song Studio')
    expect(replaceInSelection([first], 'title', '\\s*\\(Live\\)', '', true)[0].title).toBe('Song')
    expect(() => replaceInSelection([first], 'title', '[', '', true)).toThrow()
    expect(second.title).toBe('Song Live')
  })

  it('changes case without changing paths or other tags', () => {
    const result = changeCase([first], 'title', 'upper')[0]
    expect(result.title).toBe('SONG (LIVE)')
    expect(result.artist).toBe(first.artist)
    expect(result.path).toBe(first.path)
    expect(changeCase([first], 'track_number', 'upper')[0].track_number).toBe(1)
    expect(replaceInSelection([first], 'track_number', '1', 'abc', false)[0].track_number).toBe(1)
  })

  it('creates a filename from tags without path separators', () => {
    expect(fileNameFromTags({ ...first, title: 'A/B' }, '{track}. {title}')).toBe('01. A_B.mp3')
  })

  it('cleans a title and moves guest artists without duplicate names', () => {
    expect(cleanTrackMetadata({ ...first, title: '01. Song (feat. Two; Three) (Official Video)' })).toMatchObject({ title: 'Song', artist: 'One\x00Two\x00Three' })
  })
})
