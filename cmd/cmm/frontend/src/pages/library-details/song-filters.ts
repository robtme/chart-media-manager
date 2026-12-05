import { getInstrumentPrettyName } from '@utils/names'
import { stripTags } from '@utils/rich-text'
import * as model from '@wails/pkg/model/models'

export type AlbumGroup = {
    album: string
    artist: string
    key: string
    label: string
}

// CollapseState tracks album groups as collapsed-by-default plus per-album overrides, so the default
// holds for albums that only appear after a reload.
export type CollapseState = {
    byDefault: boolean
    overrides: Record<string, boolean>
}

export type DownloadFilter = 'all' | 'downloaded' | 'notDownloaded'

// Tags are dropped first, so "<color=#f00>Song</color>" sorts and matches as "Song".
const normalize = (s: string) =>
    stripTags(s || '')
        .trim()
        .normalize('NFD')
        .replace(/[\u0300-\u036f]/g, '')
        .toLowerCase()

// albumGroup keys a song's album group on normalized metadata, so "Beyoncé" and "Beyonce" group together.
export const albumGroup = (song: model.Song): AlbumGroup => {
    const artist = (song.artist || '').trim()
    const album = (song.album || '').trim()

    return {
        album,
        artist,
        key: `${normalize(artist)}|${normalize(album)}`,
        label: `${artist || 'Unknown Artist'} - ${album || 'Unknown Album'}`,
    }
}

export type SortKey = 'added' | 'album' | 'artist' | 'charter' | 'name'

export const sortOptions: { key: SortKey; label: string }[] = [
    { key: 'name', label: 'Name' },
    { key: 'artist', label: 'Artist' },
    { key: 'album', label: 'Album' },
    { key: 'charter', label: 'Charter' },
    { key: 'added', label: 'Date Added' },
]

type SongView = {
    download: DownloadFilter
    groupByAlbum: boolean
    iconNames: Record<string, string>
    query: string
    sort: SortKey
    sortDesc: boolean
}

// filterSongs applies the search and download filters, then sorts. Go applies the advanced filter.
export const filterSongs = (songs: model.Song[], view: SongView) => {
    const query = view.query.toLowerCase()
    let filtered = query ? songs.filter((song) => songSearchStr(song, view.iconNames).includes(query)) : songs.slice()

    if (view.download !== 'all') {
        const want = view.download === 'downloaded'
        filtered = filtered.filter((song) => !!song.downloaded === want)
    }

    // Normalize keys once per song, not per comparison.
    const decorated = filtered.map((song) => ({
        added: song.addedAt ? Date.parse(song.addedAt) : 0,
        album: normalize(song.album || 'Unknown Album'),
        artist: normalize(song.artist || 'Unknown Artist'),
        charter: normalize(song.charter),
        name: normalize(song.name),
        song,
    }))

    const direction = view.sortDesc ? -1 : 1

    decorated.sort((a, b) => {
        // Grouped by album, the albums stay in order and the chosen sort applies within each.
        const group = view.groupByAlbum ? a.artist.localeCompare(b.artist) || a.album.localeCompare(b.album) : 0
        const chosen = view.sort === 'added' ? a.added - b.added : a[view.sort].localeCompare(b[view.sort])

        return group || direction * chosen || a.artist.localeCompare(b.artist) || a.name.localeCompare(b.name)
    })

    return decorated.map((d) => d.song)
}

export const isCollapsed = (state: CollapseState, key: string) => state.overrides[key] ?? state.byDefault

// Caches the lowercased search haystack on the song; reloads create fresh objects. It includes the icon's
// display name, which arrives after the songs do, so nothing is cached until the names are there.
export const songSearchStr = (song: model.Song, iconNames: Record<string, string>): string => {
    const s = song as model.Song & { _searchStr?: string }
    if (s._searchStr === undefined) {
        const instruments = Object.keys(song.instruments || {})
            .map((inst) => getInstrumentPrettyName(inst).toLowerCase())
            .join(' ')
        const haystack =
            `${song.artist || ''} ${song.name || ''} ${song.album || ''} ${song.genre || ''} ${song.year || ''} ${song.icon || ''} ${iconNames[(song.icon || '').toLowerCase()] ?? ''} ${song.charter || ''} ${instruments}`.toLowerCase()
        if (Object.keys(iconNames).length === 0) return haystack
        s._searchStr = haystack
    }
    return s._searchStr
}
