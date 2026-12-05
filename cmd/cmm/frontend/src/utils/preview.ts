import { PreviewSong } from '@context/preview/context'
import { SearchDeezerPreviews } from '@wails/cmd/cmm/app'
import * as deezer from '@wails/pkg/deezer/models'

import { items } from './bindings'
import { errorMessage } from './errors'
import { stripTags } from './rich-text'

const searchURL = 'https://itunes.apple.com/search?media=music&entity=song&limit=25&term='

// Chart titles often carry formatting tags and notes like "(2x Bass Pedal)" that iTunes won't match.
const clean = (input: string) => stripTags(input).replace(/\(.*?\)|\[.*?\]/g, '')

// normalize compares names loosely, so "Mr. Brooks" matches "Mr Brooks" and "Album - EP" matches "Album".
const normalize = (input: string) =>
    clean(input)
        .toLowerCase()
        // clean leaves the space before a stripped "(Deluxe)", hence \s*.
        .replace(/ - (ep|single)\s*$/, '')
        .replace(/[^\p{L}\p{N}]/gu, '')

// versionPattern finds alternate releases. normalize strips the brackets they usually sit in, so without
// this "Care (Instrumental)" ties with "Care".
const versionPattern = /\b(?:instrumental|karaoke|a ?cappella|acapella|remix(?:ed)?|acoustic|live|demo|stripped)\b/gi
const versions = (input: string) => new Set(stripTags(input).toLowerCase().match(versionPattern))

// originalScore is a title and artist match that isn't an alternate version; album only breaks ties.
const originalScore = 14

type Candidate = {
    score: number
    track: deezer.Track
}

type ITunesResult = {
    artistName: string
    collectionName?: string
    previewUrl?: string
    trackName: string
}

const searchITunes = async (term: string): Promise<deezer.Track[]> => {
    const res = await fetch(`${searchURL}${encodeURIComponent(term)}`)
    if (!res.ok) throw new Error(res.statusText)

    const body = (await res.json()) as { results: ITunesResult[] }
    return body.results.flatMap((r) =>
        r.previewUrl
            ? [{ album: r.collectionName ?? '', artist: r.artistName, previewURL: r.previewUrl, title: r.trackName }]
            : []
    )
}

// findPreview looks the song up on iTunes, whose 30 second previews need no API key and allow CORS. Results
// mix in covers, tributes, instrumentals and remix albums, so they're scored by title, then artist, then
// whether it's a version the chart isn't, then album. The version check outranks album because
// instrumental albums share the original's name. iTunes lacks some originals entirely (Dance Gavin Dance
// only has instrumental editions), so Deezer is searched too when iTunes has no original.
export const findPreview = async (song: PreviewSong): Promise<string | undefined> => {
    const title = normalize(song.title)
    const artist = normalize(song.artist)
    const album = song.album ? normalize(song.album) : undefined
    const wanted = versions(`${song.title} ${song.album ?? ''}`)
    const score = (t: deezer.Track) =>
        (normalize(t.title) === title ? 8 : 0) +
        (normalize(t.artist) === artist ? 4 : 0) +
        ([...versions(`${t.title} ${t.album}`)].every((v) => wanted.has(v)) ? 2 : 0) +
        (normalize(t.album) === album ? 1 : 0)
    const scored = (tracks: deezer.Track[]): Candidate[] => tracks.map((track) => ({ score: score(track), track }))
    // The first top score wins, so each source's own order, then iTunes over Deezer, breaks ties.
    const best = (candidates: Candidate[]) =>
        candidates.reduce<Candidate | undefined>((top, c) => (!top || c.score > top.score ? c : top), undefined)

    const term = clean(`${song.artist} ${song.title}`)
    let candidates: Candidate[] = []
    // An iTunes outage still tries Deezer; its error is only reported if Deezer finds nothing either.
    let iTunesError: Error | undefined
    try {
        candidates = scored(await searchITunes(term))
    } catch (err) {
        iTunesError = err instanceof Error ? err : new Error(errorMessage(err))
    }

    const fromITunes = best(candidates)
    if (fromITunes && fromITunes.score >= originalScore) return fromITunes.track.previewURL

    try {
        candidates.push(...scored(items(await SearchDeezerPreviews(term))))
    } catch {
        // Deezer is only a fallback; iTunes' closest match still plays.
    }

    const found = best(candidates)
    if (!found && iTunesError) throw iTunesError
    return found?.track.previewURL
}
