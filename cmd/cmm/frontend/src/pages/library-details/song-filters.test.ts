import { describe, expect, it } from 'vitest'

import * as model from '@wails/pkg/model/models'

import { albumGroup, filterSongs, songSearchStr } from './song-filters'

const song = (fields: Partial<model.Song>) => model.Song.createFrom({ artist: '', name: '', ...fields })

const view = {
    download: 'all' as const,
    groupByAlbum: false,
    iconNames: {},
    query: '',
    sort: 'name' as const,
    sortDesc: false,
}

describe('albumGroup', () => {
    it('groups accented, tagged and differently cased metadata together', () => {
        const a = albumGroup(song({ album: 'Lemonade', artist: 'Beyoncé' }))
        const b = albumGroup(song({ album: '<b>LEMONADE</b>', artist: 'beyonce' }))

        expect(a.key).toBe(b.key)
    })
})

describe('filterSongs', () => {
    const songs = [
        song({ artist: 'Nirvana', downloaded: true, instruments: { Drums: ['Expert'] }, name: 'Lithium' }),
        song({ artist: 'Metallica', instruments: { Single: ['Expert'] }, name: 'One' }),
    ]

    it('searches display names, such as Guitar for Single', () => {
        expect(filterSongs(songs, { ...view, query: 'guitar' }).map((s) => s.name)).toEqual(['One'])
    })

    it('applies the download filter', () => {
        expect(filterSongs(songs, { ...view, download: 'downloaded' }).map((s) => s.name)).toEqual(['Lithium'])
    })

    it('sorts by the chosen key and direction', () => {
        expect(filterSongs(songs, { ...view, sortDesc: true }).map((s) => s.name)).toEqual(['One', 'Lithium'])
    })
})

describe('songSearchStr', () => {
    it.each([{ icon: 'harmonix', names: { harmonix: 'Harmonix Music' }, want: 'harmonix music' }])(
        'matches icon names that arrive after a first search',
        ({ icon, names, want }) => {
            const s = song({ icon, name: 'One' })

            songSearchStr(s, {})

            expect(songSearchStr(s, names)).toContain(want)
        }
    )
})
