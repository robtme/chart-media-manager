import { FC, useEffect, useState } from 'react'

import { useAppContext } from '@context/app/context'
import { PreviewSong } from '@context/preview/context'
import { GetSongAlbumArt } from '@wails/cmd/cmm/app'

import { ChartArt } from './chart-art'

// LRU of art data URLs (empty = no art) so paging doesn't re-read files over the bridge. Keyed by library
// and song ID; a re-download gets a new ID.
const artCacheMax = 300
const artCache = new Map<string, string>()

const artCacheGet = (key: string): string | undefined => {
    const val = artCache.get(key)
    if (val !== undefined) {
        artCache.delete(key)
        artCache.set(key, val)
    }
    return val
}

const artCacheSet = (key: string, val: string) => {
    artCache.set(key, val)
    while (artCache.size > artCacheMax) {
        const oldest = artCache.keys().next().value
        if (oldest === undefined) break
        artCache.delete(oldest)
    }
}

// useSongArt loads a song's art from its library, which knows where it lives: on disk, a remote or a
// server. It's "" while loading or when the song has none.
const useSongArt = (libraryID: string, songID: string) => {
    const [artURL, setArtURL] = useState('')

    useEffect(() => {
        const key = `${libraryID}|${songID}`
        const cached = artCacheGet(key)
        if (cached !== undefined) {
            // Served from cache with no flash of the placeholder or a bridge round-trip.
            setArtURL(cached)
            return
        }

        setArtURL('')

        // A row switched to another song drops this one's late answer.
        let stale = false
        const fetchArt = GetSongAlbumArt(libraryID, songID)
        fetchArt
            .then((url) => {
                artCacheSet(key, url || '')
                if (!stale) setArtURL(url || '')
            })
            // No art is a normal answer; the placeholder stays.
            .catch(() => undefined)

        // Rows scrolled away or switched to another song stop their (possibly remote) fetch.
        return () => {
            stale = true
            void fetchArt.cancel()
        }
    }, [libraryID, songID])

    return artURL
}

type AlbumArtProps = {
    icon: string
    libraryID: string
    // preview adds a play button for the song's preview.
    preview?: PreviewSong
    songID: string
}

// AlbumArt is a library song's art, with its source game's icon as a badge.
export const AlbumArt: FC<AlbumArtProps> = ({ icon, libraryID, preview, songID }) => {
    const { iconNames } = useAppContext()
    const artURL = useSongArt(libraryID, songID)
    const [iconFailed, setIconFailed] = useState(false)
    const normalizedIcon = (icon || '').toLowerCase()

    return (
        <ChartArt className="h-10 w-10" preview={preview} url={artURL}>
            {/* The source game's icon, when the chart has one; most custom charts don't, so nothing shows. */}
            {normalizedIcon && !iconFailed && (
                <div
                    className="absolute bottom-0 right-0 flex h-4.5 w-4.5 items-center justify-center rounded-tl-md bg-white/90 shadow-xs dark:bg-gray-900/90"
                    title={iconNames[normalizedIcon] ?? icon}
                >
                    <img
                        alt=""
                        className="h-full w-full object-contain p-px"
                        onError={() => setIconFailed(true)}
                        src={`https://sources.clonehero.net/icons/${encodeURIComponent(normalizedIcon)}.png`}
                    />
                </div>
            )}
        </ChartArt>
    )
}
