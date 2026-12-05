import { MagnifyingGlassIcon } from '@heroicons/react/24/outline'
import { FC, useEffect, useState } from 'react'

import { ChartArt } from '@components/common/chart-art'
import { Input } from '@components/common/input'
import { Modal } from '@components/common/modal'
import { useLatest } from '@utils/use-latest'
import { SearchRhythmVerseAlbums } from '@wails/cmd/cmm/app'
import * as rhythmverse from '@wails/pkg/rhythmverse/models'

type AlbumSearchModalProps = {
    onClose: () => void
    onSelect: (album: rhythmverse.Album) => void
    open: boolean
}

const minQueryLength = 3
const debounceMS = 500

const AlbumItem: FC<{ album: rhythmverse.Album; onClick: (album: rhythmverse.Album) => void }> = ({
    album,
    onClick,
}) => (
    <button
        className="flex w-full items-center gap-4 rounded-lg border border-gray-100 px-4 py-3 text-left transition-colors hover:bg-gray-50 dark:border-gray-700 dark:hover:bg-gray-700"
        onClick={() => onClick(album)}
        type="button"
    >
        <ChartArt className="h-10 w-10" url={album.album_art} />
        <div className="min-w-0 flex-1">
            <div className="truncate font-medium text-gray-900 dark:text-gray-100">{album.title}</div>
            <div className="truncate text-sm text-gray-500 dark:text-gray-400">{album.artist.name}</div>
        </div>
        <div className="shrink-0 text-xs font-medium uppercase tracking-wider text-gray-400">Select</div>
    </button>
)

export const AlbumSearchModal: FC<AlbumSearchModalProps> = ({ onClose, onSelect, open }) => {
    const [query, setQuery] = useState('')
    const [results, setResults] = useState<rhythmverse.Album[]>([])
    const [searching, setSearching] = useState(false)
    const latest = useLatest()

    useEffect(() => {
        // Clearing also drops a search still running, so it can't fill the list back in.
        if (!open || query.length < minQueryLength) {
            latest.cancel()
            setSearching(false)
            setResults([])
            if (!open) setQuery('')
            return
        }

        const timeoutID = setTimeout(
            () =>
                void latest.run(() => SearchRhythmVerseAlbums(query), {
                    failure: 'Failed to search albums',
                    onError: () => setResults([]),
                    onResult: (res) => setResults(res?.data?.albums || []),
                    setBusy: setSearching,
                }),
            debounceMS
        )
        return () => clearTimeout(timeoutID)
    }, [latest, open, query])

    const status = searching
        ? 'Searching albums...'
        : query.length < minQueryLength
          ? `Type at least ${minQueryLength} characters to search`
          : results.length === 0
            ? 'No albums found'
            : ''

    return (
        <Modal onClose={onClose} open={open} title="Search for an Album">
            <div className="space-y-4">
                <Input
                    aria-label="Album name"
                    icon={<MagnifyingGlassIcon aria-hidden="true" className="h-5 w-5 text-gray-400" />}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder="e.g. The Cost of Every Man"
                    value={query}
                />
                <div className="max-h-96 space-y-2 overflow-y-auto">
                    {status ? (
                        <div className="py-4 text-center text-sm text-gray-500" role="status">
                            {status}
                        </div>
                    ) : (
                        results.map((album) => <AlbumItem album={album} key={album.slug} onClick={onSelect} />)
                    )}
                </div>
            </div>
        </Modal>
    )
}
