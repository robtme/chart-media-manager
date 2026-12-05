import { Disclosure, DisclosureButton, DisclosurePanel } from '@headlessui/react'
import { ChevronRightIcon, MagnifyingGlassIcon } from '@heroicons/react/24/outline'
import { FC, useState } from 'react'

import { Button } from '@components/common/button'
import { Input } from '@components/common/input'
import { LibrarySelect } from '@components/common/library-select'
import { Select } from '@components/common/select'
import { collapsePanel } from '@utils/transitions'
import { useLatest } from '@utils/use-latest'
import { useLibraryChoice } from '@utils/use-library-choice'
import {
    LastFMLibraryArtists,
    LibraryArtists,
    SpotifyPlaylistArtists,
    YouTubePlaylistArtists,
} from '@wails/cmd/cmm/app'

type Source = 'lastfm' | 'library' | 'spotify' | 'youtube'

// sourceOrder is the dropdown's order: the user's own library first, as it needs nothing typed.
const sourceOrder: Source[] = ['library', 'spotify', 'youtube', 'lastfm']

// sources describes each source's dropdown option and the one field it needs.
const sources: Record<Source, { field: string; hint: string; name: string; placeholder: string }> = {
    lastfm: {
        field: 'Last.fm username',
        hint: 'Shows a random mix of artists from the library; search again for a different mix.',
        name: 'Last.fm library',
        placeholder: 'Last.fm username',
    },
    library: {
        field: 'Library',
        hint: 'Shows a random mix of the artists in the library; search again for a different mix.',
        name: 'Your library',
        placeholder: '',
    },
    spotify: {
        field: 'Spotify playlist link',
        hint: 'The playlist must be public. Spotify shows only its first 100 tracks, so long playlists may miss artists.',
        name: 'Spotify playlist',
        placeholder: 'https://open.spotify.com/playlist/...',
    },
    youtube: {
        field: 'YouTube playlist link',
        hint: 'The playlist must be public. Only the first tracks YouTube lists are read, so long playlists may miss artists.',
        name: 'YouTube playlist',
        placeholder: 'https://music.youtube.com/playlist?list=...',
    },
}

type MusicPanelProps = {
    onArtist: (artist: string) => void
}

const anyLibrary = () => true

// MusicPanel lists the artists the user listens to; picking one searches for their charts.
export const MusicPanel: FC<MusicPanelProps> = ({ onArtist }) => {
    const [source, setSource] = useState<Source>('library')
    // Each source keeps its own value, so switching back doesn't lose what was typed.
    const [values, setValues] = useState<Record<'lastfm' | 'spotify' | 'youtube', string>>({
        lastfm: '',
        spotify: '',
        youtube: '',
    })
    const libraryChoice = useLibraryChoice('musicLibrary', anyLibrary)
    const [artists, setArtists] = useState<string[] | null>(null)
    const [loading, setLoading] = useState(false)
    const latest = useLatest()

    const value = source === 'library' ? libraryChoice.value : values[source]

    const fetchArtists = () => {
        if (source === 'spotify') return SpotifyPlaylistArtists(value)
        if (source === 'youtube') return YouTubePlaylistArtists(value)
        if (source === 'lastfm') return LastFMLibraryArtists(value)
        return LibraryArtists(value)
    }

    const load = () =>
        latest.run(fetchArtists, {
            failure: "Couldn't load your music",
            onError: () => setArtists(null),
            onResult: setArtists,
            setBusy: setLoading,
        })

    const switchSource = (next: Source) => {
        // A list still loading for the old source is dropped.
        latest.cancel()
        setSource(next)
        setArtists(null)
        setLoading(false)
    }

    return (
        <Disclosure as="div" className="card px-6 py-4">
            <DisclosureButton className="group flex w-full cursor-pointer items-center gap-1 rounded-sm text-sm font-medium text-gray-900 focus:outline-hidden data-focus:ring-2 data-focus:ring-sky-500 dark:text-gray-100">
                <ChevronRightIcon
                    aria-hidden="true"
                    className="h-4 w-4 transition-transform duration-200 group-data-open:rotate-90 motion-reduce:transition-none"
                />
                Search from your music
            </DisclosureButton>

            <DisclosurePanel className={collapsePanel} transition>
                {/* The padding keeps focus rings on the edge fields and chips from being clipped. */}
                <div className="-mx-1 -mb-1 overflow-hidden px-1 pb-1">
                    <div className="space-y-4 pt-4">
                        <form
                            className="flex flex-col gap-2 sm:flex-row sm:items-end"
                            onSubmit={(e) => {
                                e.preventDefault()
                                void load()
                            }}
                        >
                            <Select
                                aria-label="Music source"
                                className="sm:w-56"
                                onChange={(e) => switchSource(e.target.value as Source)}
                                size="sm"
                                value={source}
                            >
                                {sourceOrder.map((key) => (
                                    <option key={key} value={key}>
                                        {sources[key].name}
                                    </option>
                                ))}
                            </Select>
                            {source === 'library' ? (
                                <LibrarySelect
                                    aria-label={sources.library.field}
                                    choice={libraryChoice}
                                    className="flex-1"
                                    size="sm"
                                />
                            ) : (
                                <Input
                                    aria-label={sources[source].field}
                                    autoComplete="off"
                                    className="flex-1"
                                    onChange={(e) => setValues((prev) => ({ ...prev, [source]: e.target.value }))}
                                    placeholder={sources[source].placeholder}
                                    size="sm"
                                    type="text"
                                    value={value}
                                />
                            )}
                            <Button
                                disabled={!value.trim() || loading}
                                icon={<MagnifyingGlassIcon aria-hidden="true" className="h-4 w-4" />}
                                loading={loading}
                                size="sm"
                                type="submit"
                            >
                                {loading ? 'Searching...' : 'Search'}
                            </Button>
                        </form>

                        <p className="text-xs text-gray-500 dark:text-gray-400">{sources[source].hint}</p>

                        {artists && artists.length === 0 && (
                            <p className="text-sm text-gray-500 dark:text-gray-400">Nothing here.</p>
                        )}

                        {!!artists?.length && (
                            <div className="flex flex-wrap gap-2">
                                {artists.map((artist) => (
                                    <button
                                        className="cursor-pointer rounded-full border border-gray-200 bg-gray-50 px-3 py-1 text-xs text-gray-700 transition-colors duration-150 hover:border-sky-300 hover:bg-sky-100 hover:text-sky-700 focus:outline-hidden focus-visible:ring-2 focus-visible:ring-sky-500 dark:border-gray-700 dark:bg-gray-800 dark:text-gray-300 dark:hover:border-sky-700 dark:hover:bg-sky-900/40 dark:hover:text-sky-300"
                                        key={artist}
                                        onClick={() => onArtist(artist)}
                                        type="button"
                                    >
                                        {artist}
                                    </button>
                                ))}
                            </div>
                        )}
                    </div>
                </div>
            </DisclosurePanel>
        </Disclosure>
    )
}
