import { beforeEach, describe, expect, it, vi } from 'vitest'

const searchDeezer = vi.hoisted(() => vi.fn())

vi.mock('@wails/cmd/cmm/app', () => ({ SearchDeezerPreviews: searchDeezer }))

import { findPreview } from './preview'

type Track = { album: string; artist: string; previewURL: string; title: string }

const track = (title: string, artist: string, previewURL: string): Track => ({
    album: '',
    artist,
    previewURL,
    title,
})

const iTunes = (tracks: Track[]) =>
    vi.fn().mockResolvedValue({
        json: () =>
            Promise.resolve({
                results: tracks.map((t) => ({
                    artistName: t.artist,
                    collectionName: t.album,
                    previewUrl: t.previewURL,
                    trackName: t.title,
                })),
            }),
        ok: true,
    })

describe('findPreview', () => {
    beforeEach(() => searchDeezer.mockReset())

    it.each([
        {
            deezer: [],
            itunes: [track('Care (Instrumental)', 'A', 'itunes-instrumental'), track('Care', 'A', 'itunes-original')],
            name: 'an iTunes original beats an alternate version',
            want: 'itunes-original',
        },
        {
            deezer: [track('Care', 'A', 'deezer-original')],
            itunes: [track('Care (Instrumental)', 'A', 'itunes-instrumental')],
            name: 'Deezer supplies the original iTunes lacks',
            want: 'deezer-original',
        },
        {
            deezer: [],
            itunes: [track('Other', 'B', 'itunes-other')],
            name: 'the closest match plays when nothing matches',
            want: 'itunes-other',
        },
        {
            deezer: [],
            itunes: [],
            name: 'no results gives no URL',
            want: undefined,
        },
    ])('$name', async ({ deezer, itunes, want }) => {
        vi.stubGlobal('fetch', iTunes(itunes))
        searchDeezer.mockResolvedValue(deezer)

        expect(await findPreview({ artist: 'A', title: 'Care' })).toBe(want)
    })
})
