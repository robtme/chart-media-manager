import {
    ArrowDownTrayIcon,
    ArrowPathIcon,
    CloudArrowDownIcon,
    MagnifyingGlassIcon,
    XMarkIcon,
} from '@heroicons/react/24/outline'
import { FC, memo, useCallback, useEffect, useEffectEvent, useMemo, useRef, useState } from 'react'

import { Button } from '@components/common/button'
import { CheckboxField } from '@components/common/checkbox-field'
import { EmptyState } from '@components/common/empty-state'
import { FilterField, FilterPills } from '@components/common/filter-pills'
import { Input } from '@components/common/input'
import { LibrarySelect } from '@components/common/library-select'
import { LoadingState } from '@components/common/loading-state'
import { Pagination } from '@components/common/pagination'
import { useDownloadQueue } from '@context/download-queue/context'
import { usePreviewControls } from '@context/preview/context'
import { confirm } from '@utils/confirm'
import { queueKey, resultKey } from '@utils/downloads'
import { openExternal } from '@utils/open-external'
import { plural } from '@utils/plural'
import { useElapsed } from '@utils/use-elapsed'
import { useLatest } from '@utils/use-latest'
import { useDownloadTarget } from '@utils/use-library-choice'
import { useQueueChart } from '@utils/use-queue-chart'
import { useRun } from '@utils/use-run'
import { DownloadSongs, LatestCharts } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'
import * as rhythmverse from '@wails/pkg/rhythmverse/models'

import { AlbumSearchModal } from './album-search'
import { MusicPanel } from './music'
import { ResultGroup, SearchField } from './result-card'
import { allSources, bulkDownloads, search, SearchForm, searchProgress, sourcesLabel, summarizeResults } from './search'
import { SourceNotice } from './source-notice'
import { SourcesDropdown } from './sources-dropdown'

type FindChartsProps = {
    // linkedArtist opens the page on a search for that artist's charts, e.g. from a library.
    linkedArtist?: string
    // onReset starts the page over; the page stays mounted between visits, so it can't just be left.
    onReset: () => void
}

const FindCharts: FC<FindChartsProps> = ({ linkedArtist, onReset }) => {
    const { stop: stopPreview } = usePreviewControls()
    // libraryID is the library charts download into, and the one results are checked against for duplicates.
    const target = useDownloadTarget()
    const libraryID = target.value
    const [sources, setSources] = useState(allSources)
    const [query, setQuery] = useState('')
    const [page, setPage] = useState(1)
    // Restarts with each search, even one replacing a running one.
    const [searchStarted, setSearchStarted] = useState<null | number>(null)
    const searching = searchStarted !== null
    const setBusy = useCallback((busy: boolean) => setSearchStarted(busy ? Date.now() : null), [])
    const progress = searchProgress(useElapsed(searchStarted))
    const [results, setResults] = useState<model.SearchResponse | null>(null)
    const [showNonMatching, setShowNonMatching] = useState(false)
    const [showDuplicates, setShowDuplicates] = useState(false)
    const [showBlocked, setShowBlocked] = useState(false)
    const [sortByDownloads, setSortByDownloads] = useState(false)
    const [albumModalOpen, setAlbumModalOpen] = useState(false)
    const [artist, setArtist] = useState(linkedArtist ?? '')
    const [album, setAlbum] = useState('')
    const [albumSlug, setAlbumSlug] = useState('')
    const [charter, setCharter] = useState('')
    // A filter searches by that field alone in place of the text query: the sources can't combine them.
    const filtering = !!(artist || album || charter)
    // Bumped when a clicked result replaces the filter, so the filter bar drops a pill added but left empty.
    const [filterResets, setFilterResets] = useState(0)
    // latest shows the newest charts in place of search results, until the user searches for something.
    const [latest, setLatest] = useState(!linkedArtist)
    // A newer search or feed load cancels the one in flight, so superseded searches stop hitting the chart
    // sites.
    const searchCall = useLatest()
    const queueChart = useQueueChart()
    const run = useRun()
    const { queue } = useDownloadQueue()
    // Results already queued for this library; a failed job can be queued again.
    const queued = useMemo(
        () =>
            new Set(
                queue
                    .filter(
                        (job) => job.libraryID === libraryID && job.status !== model.DownloadStatus.DownloadStatusFailed
                    )
                    .map((job) => queueKey(job.result))
            ),
        [libraryID, queue]
    )
    // pendingSearch runs a search once the fields set for it have rendered: a clicked artist, album or
    // charter, or changed sources.
    const pendingSearch = useRef(false)
    // submitted is the search last run from page 1, which paging, retries and a new destination repeat.
    const submitted = useRef<{ form: SearchForm; sources: model.Source[] } | null>(null)

    // fetchLatest depends only on the destination, so the effect below re-runs only when that changes.
    const fetchLatest = useCallback(
        (newPage: number, refresh: boolean) => {
            if (newPage === 1) {
                setResults(null)
                stopPreview()
            }

            return searchCall.run(() => LatestCharts({ libraryID, page: newPage }, refresh), {
                failure: "Couldn't load the latest charts",
                onResult: (res) => {
                    setResults(res)
                    setPage(newPage)
                },
                setBusy,
            })
        },
        [libraryID, searchCall, setBusy, stopPreview]
    )

    // Duplicate flags depend on the destination library, so a new destination reloads the feed.
    useEffect(() => {
        if (latest) void fetchLatest(1, false)
    }, [fetchLatest, latest])

    // A search is run again for a new destination, for the same reason, also while its first page loads.
    const searchAgain = useEffectEvent(() => {
        if (!latest) void runSearch(results ? page : 1)
    })
    useEffect(() => {
        searchAgain()
    }, [libraryID])

    // searchFor looks for more charts by a result's artist, album or charter, as an advanced search.
    const searchFor = (field: SearchField, value: string) => {
        resetAdvanced()
        setQuery('')
        setFilterResets((n) => n + 1)
        if (field === 'artist') setArtist(value)
        else if (field === 'album') setAlbum(value)
        else setCharter(value)
        pendingSearch.current = true
        window.scrollTo({ behavior: 'smooth', top: 0 })
    }

    const resetAdvanced = () => {
        setArtist('')
        setAlbum('')
        setAlbumSlug('')
        setCharter('')
    }

    // A search is run again for the new sources; the latest charts are just filtered to them.
    const handleSourcesChange = (next: model.Source[]) => {
        setSources(next)
        if (!latest) pendingSearch.current = true
    }

    // runSearch pages through the submitted search, not the form as edited since.
    const runSearch = async (newPage: number) => {
        if (!submitted.current) return
        const { form, sources: submittedSources } = submitted.current

        await searchCall.run(() => search(submittedSources, { libraryID, page: newPage }, form), {
            failure: 'Search failed',
            // The page only moves once it has actually loaded.
            onResult: (res) => {
                setResults(res)
                setPage(newPage)
            },
            setBusy,
        })
    }

    const handleSearch = async () => {
        if (!query && !filtering) {
            // An empty search goes back to the latest charts.
            if (latest) void fetchLatest(1, false)
            else setLatest(true)
            return
        }

        setLatest(false)
        // A new search replaces the results, so a preview started from them ends too; paging stops it in Pagination.
        setResults(null)
        stopPreview()

        submitted.current = {
            form: { album, albumSlug, artist, charter, query: filtering ? '' : query },
            sources,
        }
        await runSearch(1)
    }

    const handleDownload = async (result: model.SearchResult) => {
        if (!result.directDownload) {
            const question =
                'Direct download is not supported for this source. Would you like to open the download page in your browser?'
            if (await confirm('Manual Download Required', question)) {
                void openExternal(result.downloadURL)
            }
            return
        }

        await queueChart(libraryID, result)
    }

    const handleDownloadAll = async () => {
        const question = `Queue ${plural(bulk.length, 'chart')}? That's the recommended chart of each song shown on this page, leaving out any already in the library, blocked, known to miss your required difficulties, or queued.`
        if (!(await confirm('Download All', question))) return

        await run(() => DownloadSongs(libraryID, bulk), {
            failure: 'Download failed',
            success: `${plural(bulk.length, 'chart')} added to queue`,
        })
    }

    const handleAlbumSelect = (selected: rhythmverse.Album) => {
        setAlbum(selected.title)
        setAlbumSlug(selected.slug)
        setArtist('')
        setCharter('')
        setAlbumModalOpen(false)
    }

    const filterFields: FilterField<SearchField>[] = [
        { key: 'artist', label: 'Artist' },
        { key: 'album', label: 'Album', onPick: () => setAlbumModalOpen(true) },
        { key: 'charter', label: 'Charter' },
    ]

    const handleFilterChange = (field: SearchField, value: string) => {
        if (field === 'artist') setArtist(value)
        else if (field === 'charter') setCharter(value)
        else {
            // An album is only ever picked from RhythmVerse's album search, which sets both; this clears it.
            setAlbum(value)
            setAlbumSlug('')
        }
    }

    const totalPages = results?.pages ?? 0

    const { hiddenBy, summary, visible } = useMemo(
        () =>
            summarizeResults(results?.results || [], sources, {
                showBlocked,
                showDuplicates,
                showNonMatching,
                sortByDownloads,
            }),
        [results, showBlocked, showDuplicates, showNonMatching, sortByDownloads, sources]
    )
    const bulk = useMemo(() => bulkDownloads(visible, queued), [queued, visible])

    useEffect(() => {
        if (!pendingSearch.current) return
        pendingSearch.current = false
        void handleSearch()
    })

    // A linked artist searches on mount. Not through pendingSearch: StrictMode's remount cancels the first
    // search (useLatest cancels on unmount), and a ref consumed by it would never search again, leaving the
    // spinner up. This effect simply runs again.
    const searchLinkedArtist = useEffectEvent(() => void handleSearch())
    useEffect(() => {
        if (linkedArtist) searchLinkedArtist()
    }, [linkedArtist])

    // Shown beside the results header while a new page or refresh loads over the faded current one.
    const updating = searching && (
        <span className="text-sky-600 dark:text-sky-400" role="status">
            {' '}
            · Updating...{progress && ` ${progress}`}
        </span>
    )

    return (
        <div className="space-y-6">
            <div className="card p-6 pb-4">
                <form
                    className="space-y-4"
                    onSubmit={(e) => {
                        e.preventDefault()
                        void handleSearch()
                    }}
                >
                    <div className="flex flex-col gap-4 sm:flex-row sm:gap-2">
                        <Input
                            aria-label="Search"
                            className="flex-1"
                            disabled={filtering}
                            icon={<MagnifyingGlassIcon aria-hidden="true" className="h-5 w-5 text-gray-400" />}
                            onChange={(e) => setQuery(e.target.value)}
                            placeholder={
                                filtering
                                    ? 'Remove the filter below to search by text'
                                    : `Search ${sourcesLabel(sources)}...`
                            }
                            size="sm"
                            trailing={
                                (!latest || query !== '' || filtering) && (
                                    <button
                                        aria-label="Clear search"
                                        className="flex h-8 items-center rounded-r-lg border border-l-0 border-gray-300 bg-gray-50 px-2.5 text-gray-500 transition-colors hover:text-sky-500 dark:border-gray-600 dark:bg-gray-800"
                                        onClick={onReset}
                                        title="Clear the search and go back to the latest charts"
                                        type="button"
                                    >
                                        <XMarkIcon aria-hidden="true" className="h-4 w-4" />
                                    </button>
                                )
                            }
                            type="text"
                            value={filtering ? '' : query}
                        />
                        <div className="flex gap-2 sm:shrink-0">
                            <SourcesDropdown onChange={handleSourcesChange} sources={sources} />
                            <Button
                                disabled={searching}
                                icon={<MagnifyingGlassIcon aria-hidden="true" className="h-4 w-4" />}
                                loading={searching}
                                size="sm"
                                type="submit"
                            >
                                {searching ? 'Searching...' : 'Search'}
                            </Button>
                        </div>
                    </div>

                    <FilterPills
                        emptyHint="Or search by artist, album or charter"
                        fields={filterFields}
                        key={filterResets}
                        max={1}
                        onChange={handleFilterChange}
                        onClear={resetAdvanced}
                        values={{ album, artist, charter }}
                    />

                    <div className="flex flex-col items-end gap-4 border-t border-gray-100 pt-2 dark:border-gray-700 sm:flex-row">
                        <LibrarySelect
                            choice={target}
                            className="w-full sm:w-64"
                            emptyLabel="No libraries found"
                            label="Download to:"
                            labelClassName="label-caps"
                            size="sm"
                        />

                        <div className="flex-1" />

                        <div className="pb-1">
                            <CheckboxField
                                checked={showDuplicates}
                                label="Show duplicates"
                                onChange={setShowDuplicates}
                            />
                        </div>
                        <div className="pb-1">
                            <CheckboxField
                                checked={showNonMatching}
                                label="Show non-matching"
                                onChange={setShowNonMatching}
                            />
                        </div>
                        <div className="pb-1">
                            <CheckboxField checked={showBlocked} label="Show blocked" onChange={setShowBlocked} />
                        </div>
                        <div
                            className="pb-1"
                            title="Orders this page; only RhythmVerse counts downloads, so Chorus charts come after"
                        >
                            <CheckboxField
                                checked={sortByDownloads}
                                label="Most downloads first"
                                onChange={setSortByDownloads}
                            />
                        </div>
                    </div>
                </form>
            </div>

            <MusicPanel onArtist={(artist) => searchFor('artist', artist)} />

            <AlbumSearchModal
                onClose={() => setAlbumModalOpen(false)}
                onSelect={handleAlbumSelect}
                open={albumModalOpen}
            />

            {results && (
                <div className="space-y-4">
                    {!!results.unavailable?.length && (
                        <SourceNotice
                            onRetry={() => void (latest ? fetchLatest(page, page === 1) : runSearch(page))}
                            retrying={searching}
                            sources={latest ? allSources : sources}
                            unavailable={results.unavailable}
                        />
                    )}
                    {visible.length > 0 ? (
                        <>
                            <div className="flex items-center justify-between gap-4">
                                {latest ? (
                                    <h2 className="text-sm font-medium text-gray-500">
                                        <span className="font-semibold text-gray-900 dark:text-gray-100">
                                            Latest charts
                                        </span>{' '}
                                        · newest uploads on Chorus and RhythmVerse
                                        {updating}
                                    </h2>
                                ) : (
                                    <h2 className="text-sm font-medium text-gray-500">
                                        {results.found.toLocaleString()} songs found{summary}
                                        {updating}
                                    </h2>
                                )}
                                <div className="flex shrink-0 gap-2">
                                    <Button
                                        disabled={searching || !libraryID || bulk.length === 0}
                                        icon={<ArrowDownTrayIcon aria-hidden="true" className="h-4 w-4" />}
                                        onClick={() => void handleDownloadAll()}
                                        size="sm"
                                        variant="secondary"
                                    >
                                        Download all ({bulk.length})
                                    </Button>
                                    {latest && (
                                        <Button
                                            icon={<ArrowPathIcon aria-hidden="true" className="h-4 w-4" />}
                                            loading={searching}
                                            onClick={() => void fetchLatest(1, true)}
                                            size="sm"
                                            variant="secondary"
                                        >
                                            Refresh
                                        </Button>
                                    )}
                                </div>
                            </div>

                            {/* The current page stays up, faded, until the next one arrives. */}
                            <div
                                aria-busy={searching}
                                className={`grid grid-cols-1 gap-4 transition-opacity ${searching ? 'opacity-50' : ''}`}
                            >
                                {visible.map((song) => (
                                    // -m-px p-px keeps the clipped hover edge visible.
                                    <div
                                        className="-m-px p-px"
                                        key={resultKey(song)}
                                        title={libraryID ? undefined : 'Create a library to download charts into'}
                                    >
                                        <ResultGroup
                                            disabled={searching || !libraryID}
                                            onDownload={(s) => void handleDownload(s)}
                                            onSearch={searchFor}
                                            queued={queued}
                                            song={song}
                                        />
                                    </div>
                                ))}
                            </div>
                        </>
                    ) : (
                        <div className="rounded-xl border border-dashed border-gray-300 bg-white dark:border-gray-700 dark:bg-gray-800">
                            <EmptyState
                                description={
                                    hiddenBy.length
                                        ? `All results filtered out. Try enabling ${hiddenBy.join(' or ')}.`
                                        : 'Try adjusting your search or requirements.'
                                }
                                icon={MagnifyingGlassIcon}
                                title="No results found"
                            />
                        </div>
                    )}

                    {totalPages > 1 && (
                        <div className="overflow-hidden rounded-xl border border-gray-200 dark:border-gray-700">
                            <Pagination
                                currentPage={page}
                                disabled={searching}
                                onPageChange={(p) => {
                                    // The pager sits below the results, so bring their top, and the loading state, into view.
                                    window.scrollTo({ behavior: 'smooth', top: 0 })
                                    void (latest ? fetchLatest(p, false) : runSearch(p))
                                }}
                                totalPages={totalPages}
                            />
                        </div>
                    )}
                </div>
            )}

            {!results && (
                <div className="border-2 border-dashed border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-800 sm:rounded-xl">
                    {searching ? (
                        <LoadingState
                            message={latest ? 'Loading the latest charts...' : 'Searching...'}
                            submessage={[latest ? '' : `Looking for songs in ${sourcesLabel(sources)}`, progress]
                                .filter(Boolean)
                                .join(' · ')}
                        />
                    ) : (
                        <EmptyState
                            description="Find and download songs directly to your library."
                            icon={CloudArrowDownIcon}
                            title={`Search ${sourcesLabel(sources)}`}
                        />
                    )}
                </div>
            )}
        </div>
    )
}

// Memoized: the page stays mounted, and re-rendering its hundreds of results on every navigation
// (which re-renders its parent) stalls the click that shows it.
export default memo(FindCharts)
