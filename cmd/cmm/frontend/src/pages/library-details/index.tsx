import {
    ArrowPathIcon,
    CloudArrowDownIcon,
    FolderOpenIcon,
    InboxArrowDownIcon,
    MagnifyingGlassIcon,
    MinusCircleIcon,
    QueueListIcon,
} from '@heroicons/react/24/outline'
import { Dialogs, Events } from '@wailsio/runtime'
import { FC, useEffect, useMemo, useRef, useState } from 'react'
import { useParams, useSearchParams } from 'react-router-dom'

import { CleanupResults } from '@components/common/cleanup-results'
import { EmptyState } from '@components/common/empty-state'
import { Input } from '@components/common/input'
import { LoadingState } from '@components/common/loading-state'
import { pageSize } from '@components/common/pagination'
import EditLibraryModal from '@components/forms/edit-library'
import { useAppContext } from '@context/app/context'
import { items } from '@utils/bindings'
import { errorCode, errorMessage } from '@utils/errors'
import { plural } from '@utils/plural'
import { useCleanup } from '@utils/use-cleanup'
import { useLatest } from '@utils/use-latest'
import { useRun } from '@utils/use-run'
import { useToast } from '@utils/use-toast'
import { FindSongsByLibraryID, ImportSongsToLibrary } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { AdvancedFilter } from './advanced-filter'
import { EditSongModal } from './edit-song'
import { Header } from './header'
import { OperationProgress } from './operation-progress'
import { SharingModal } from './sharing'
import { CollapseState, filterSongs, songSearchStr, SortKey } from './song-filters'
import { SongTable } from './song-table'
import { SongStatus, StatusFilter } from './status-filter'
import { useLibraryActions } from './use-library-actions'
import { useSongActions } from './use-song-actions'
import { ViewOptionsDropdown } from './view-options-dropdown'

const searchDebounceMS = 300

// noCapabilities stands in while the library loads.
const noCapabilities = new model.LibraryCapabilities()

// The op kind is unknown when another mount of the page started it.
const difficultyTitles = {
    '': 'Updating Difficulties',
    'generate': 'Generating Difficulties',
    'remove': 'Removing Generated Difficulties',
}
const difficultyVerbs = { '': 'Processing', 'generate': 'Generating', 'remove': 'Clearing' }

const LibraryDetails: FC<{ id: string }> = ({ id }) => {
    const toast = useToast()
    const run = useRun()
    const { difficultyProgress, iconNames, libraries, refreshServers, restoreProgress, serversLoaded, syncProgress } =
        useAppContext()

    const library = libraries.find((l) => l.id === id) ?? null
    const can = library?.capabilities ?? noCapabilities
    const type = library?.type
    const isServer = type === model.LibraryType.LibraryServer

    const [adding, setAdding] = useState(false)
    const [editModalOpen, setEditModalOpen] = useState(false)
    // The edited song's ID, so the modal shows the row as reloaded after a change.
    const [editingID, setEditingID] = useState('')
    const [notFound, setNotFound] = useState(false)

    // ?search= pre-fills the search, so other pages can link straight to a song.
    const [searchParams] = useSearchParams()
    const [searchQuery, setSearchQuery] = useState(() => searchParams.get('search') ?? '')
    const [debouncedSearchQuery, setDebouncedSearchQuery] = useState('')
    const [status, setStatus] = useState<SongStatus>('all')
    const showArchived = status === 'archived'
    const [currentPage, setCurrentPage] = useState(1)
    const [sort, setSort] = useState<SortKey>('added')
    const [sortDesc, setSortDesc] = useState(true)
    const [groupByAlbum, setGroupByAlbum] = useState(false)
    const [collapse, setCollapse] = useState<CollapseState>({ byDefault: false, overrides: {} })
    const [advancedFilter, setAdvancedFilter] = useState(() => new model.SongFilter())
    // Bumped when a table click replaces the filters, so the filter bar drops pills added but left empty.
    const [filterResets, setFilterResets] = useState(0)

    // Lists may be stale (a just-created library): refresh once, then give up and show the empty state.
    const refreshedRef = useRef(false)

    useEffect(() => {
        if (library || !serversLoaded) return

        if (!refreshedRef.current) {
            refreshedRef.current = true
            void refreshServers()
        } else {
            setNotFound(true)
        }
    }, [libraries, library, refreshServers, serversLoaded])

    const [songs, setSongs] = useState<model.Song[]>([])
    const [archivedSongs, setArchivedSongs] = useState<model.Song[]>([])
    const [loading, setLoading] = useState(true)

    const filterKey = JSON.stringify(advancedFilter)
    // Last filter fetched, so the debounce skips refetching an unchanged filter.
    const loadedFilterKey = useRef<string | null>(null)
    const songsCall = useLatest()

    const reload = () => {
        loadedFilterKey.current = filterKey

        return songsCall.run(
            () => {
                const active = FindSongsByLibraryID(
                    id,
                    model.SongFilter.createFrom({ ...advancedFilter, archived: false })
                )
                const archived = can.archive
                    ? FindSongsByLibraryID(id, model.SongFilter.createFrom({ ...advancedFilter, archived: true }))
                    : null

                // Cancelling the load cancels both lists.
                return Object.assign(
                    Promise.all([
                        active.then(items),
                        // The archive is extra: an unreachable server shouldn't hide the songs that did load.
                        archived
                            ? archived.then(items).catch((err: unknown): model.Song[] => {
                                  if (errorCode(err) !== 'canceled')
                                      toast.error(`Failed to load archived songs: ${errorMessage(err)}`)
                                  return []
                              })
                            : [],
                    ]),
                    { cancel: () => [active, archived].forEach((call) => void call?.cancel()) }
                )
            },
            {
                failure: 'Failed to load songs',
                onResult: ([active, archived]) => {
                    setSongs(active)
                    setArchivedSongs(archived)
                },
                setBusy: setLoading,
            }
        )
    }

    const reloadRef = useRef(reload)
    reloadRef.current = reload
    // The last row found for the edited song: a reload whose filters no longer match it keeps the modal open.
    const editedRef = useRef<model.Song | null>(null)
    const found = [...songs, ...archivedSongs].find((song) => song.id === editingID)
    if (found) editedRef.current = found
    const songToEdit = editingID ? editedRef.current : null

    const cleanup = useCleanup([id], () => void reload())
    const {
        actions,
        changingDifficulties,
        difficultiesActive,
        handleConfirmShare,
        handleIndex,
        handleStopSync,
        indexing,
        restoreActive,
        restoring,
        setSharingModalOpen,
        shareActions,
        sharingModalOpen,
        syncActive,
    } = useLibraryActions({ can, cleanup, id, isServer, library, onEdit: () => setEditModalOpen(true), reload })

    // A long operation started from another mount of this page ends here too, so the lists reload.
    const running = !!(syncProgress[id] || restoreProgress[id] || difficultyProgress[id])
    const wasRunning = useRef(running)
    useEffect(() => {
        if (wasRunning.current && !running) void reloadRef.current()
        wasRunning.current = running
    }, [reloadRef, running])

    // Reloads only when the library's data source changes, not on every list refresh.
    useEffect(() => {
        if (library?.id) void reloadRef.current()
    }, [library?.id, library?.path, library?.type, reloadRef])

    useEffect(() => {
        const timer = setTimeout(() => {
            setDebouncedSearchQuery(searchQuery)
            if (filterKey !== loadedFilterKey.current) void reloadRef.current()
        }, searchDebounceMS)
        return () => clearTimeout(timer)
    }, [filterKey, loadedFilterKey, reloadRef, searchQuery])

    const handleAddPaths = async (paths: string[]) => {
        const ok = await run(
            async () => {
                // Converting a game package takes a while; the result toast replaces this one.
                toast.info('Adding songs...', 0)
                const result = await ImportSongsToLibrary(id, paths)
                const added = `${plural(result?.added ?? 0, 'song')} added${isServer ? ' to server' : ''}`
                const archived = result?.archived ?? []
                const failed = result?.failed ?? []
                // Archived songs aren't in the library view, so say where they went and why; it takes a while to read.
                const notes = [
                    ...(archived.length ? [`Archived by cleanup rules: ${archived.join('; ')}`] : []),
                    ...(failed.length ? [`Failed: ${failed.join('; ')}`] : []),
                ]
                if (notes.length) toast.info(`${added}. ${notes.join('. ')}`, 10_000)
                else toast.success(added)
            },
            { failure: 'Failed to add songs', setBusy: setAdding }
        )
        if (ok) void reload()
    }

    // The Wails drop callback is registered once, so it calls through a ref to the current handler.
    const dropHandler = useRef<(paths: string[]) => void>(() => undefined)
    dropHandler.current = (paths) => {
        if (!can.addSongs) return
        // A second drop of the same file mid-import would add it twice.
        if (adding) toast.info('Still adding the previous songs')
        else void handleAddPaths(paths)
    }

    // Fires only over the data-file-drop-target root below.
    useEffect(
        () =>
            Events.On('filesDropped', ({ data }) => {
                if (data?.length) dropHandler.current(data)
            }),
        []
    )

    const filteredSongs = useMemo(
        () =>
            filterSongs(showArchived ? archivedSongs : songs, {
                // Archived songs have no download state, so the download filter doesn't apply to them.
                download: can.sync && status !== 'archived' ? status : 'all',
                groupByAlbum,
                iconNames,
                query: debouncedSearchQuery,
                sort,
                sortDesc,
            }),
        [
            archivedSongs,
            can.sync,
            debouncedSearchQuery,
            groupByAlbum,
            iconNames,
            showArchived,
            songs,
            status,
            sort,
            sortDesc,
        ]
    )

    // A view change goes back to page 1; deletes don't, so sequential deletes keep their place.
    useEffect(() => {
        setCurrentPage(1)
    }, [debouncedSearchQuery, status, sort, sortDesc, groupByAlbum, advancedFilter])

    const page = Math.min(currentPage, Math.max(1, Math.ceil(filteredSongs.length / pageSize)))

    const archivedMatchCount = useMemo(() => {
        const query = debouncedSearchQuery.toLowerCase()
        if (!query || showArchived) return 0

        return archivedSongs.filter((song) => songSearchStr(song, iconNames).includes(query)).length
    }, [archivedSongs, debouncedSearchQuery, iconNames, showArchived])

    const handleAddSongs = () =>
        run(
            async () => {
                const paths = await Dialogs.OpenFile({
                    AllowsMultipleSelection: true,
                    // Rock Band packages have no extension, so they need the all-files entry.
                    Filters: [
                        { DisplayName: 'Song Packages', Pattern: '*.zip;*.rar;*.7z;*.sng' },
                        { DisplayName: 'All Files', Pattern: '*' },
                    ],
                    Title: 'Add Songs',
                })
                if (paths?.length) await handleAddPaths(paths)
            },
            { failure: 'Failed to add songs' }
        )

    const handleToggleAlbum = (key: string) =>
        setCollapse((prev) => ({
            ...prev,
            overrides: { ...prev.overrides, [key]: !(prev.overrides[key] ?? prev.byDefault) },
        }))

    const rowActions = useSongActions({
        cleanup,
        id,
        library,
        onEdit: (song) => setEditingID(song.id),
        onFilter: (filter) => {
            setSearchQuery('')
            setAdvancedFilter(filter)
            setFilterResets((n) => n + 1)
        },
        reload,
        restoring,
        setArchivedSongs,
        setSongs,
        showArchived,
    })

    if (!library) {
        return notFound ? (
            <EmptyState description="It may have been deleted." icon={FolderOpenIcon} title="Library not found" />
        ) : (
            <LoadingState />
        )
    }

    return (
        // Wails handles native drags itself (no DOM drag events on macOS/Linux) and marks the hovered
        // drop target with file-drop-target-active, which shows the overlay.
        <div className="group/drop flex flex-1 flex-col space-y-6" data-file-drop-target={can.addSongs || undefined}>
            {/* Shown while files are dragged over the page. */}
            <div className="pointer-events-none fixed inset-0 z-50 hidden items-center justify-center bg-sky-500/25 backdrop-blur-xs group-[.file-drop-target-active]/drop:flex">
                <div className="flex flex-col items-center rounded-2xl border-4 border-dashed border-sky-500 bg-white p-8 shadow-2xl dark:bg-gray-800">
                    <InboxArrowDownIcon aria-hidden="true" className="h-16 w-16 animate-bounce text-sky-500" />
                    <h3 className="mt-4 text-xl font-bold text-gray-900 dark:text-gray-100">Drop songs to add</h3>
                    <p className="text-gray-500 dark:text-gray-400">ZIP, RAR, 7z, SNG, Rock Band packages or folders</p>
                </div>
            </div>

            <Header
                actions={actions}
                adding={adding}
                indexing={indexing}
                library={library}
                onAddSongs={() => void handleAddSongs()}
                onIndex={() => void handleIndex()}
                shareActions={shareActions}
            />

            <SharingModal
                library={library}
                onClose={() => setSharingModalOpen(false)}
                onConfirm={(ip, port) => void handleConfirmShare(ip, port)}
                open={sharingModalOpen}
            />

            {syncActive && (
                <OperationProgress
                    fallback="Fetching manifest and comparing songs..."
                    icon={CloudArrowDownIcon}
                    iconClassName="animate-bounce"
                    onStop={() => void handleStopSync()}
                    progress={syncProgress[id]}
                    title="Syncing Library"
                    verb="Downloading"
                />
            )}

            {restoreActive && (
                <OperationProgress
                    fallback="Preparing to restore all archived songs..."
                    icon={ArrowPathIcon}
                    iconClassName="animate-spin"
                    progress={restoreProgress[id]}
                    title="Restoring Archived Songs"
                    verb="Restoring"
                />
            )}

            {difficultiesActive && (
                <OperationProgress
                    fallback="Finding songs..."
                    icon={changingDifficulties === 'remove' ? MinusCircleIcon : QueueListIcon}
                    iconClassName="animate-pulse"
                    progress={difficultyProgress[id]}
                    title={difficultyTitles[changingDifficulties]}
                    verb={difficultyVerbs[changingDifficulties]}
                />
            )}

            <CleanupResults cleanup={cleanup} />

            <div className="card">
                <div className="flex flex-col items-start justify-between gap-4 px-4 py-5 sm:flex-row sm:items-center sm:gap-2 sm:px-6">
                    <h3 className="flex items-center gap-2 text-lg font-medium leading-6 text-gray-900 dark:text-gray-100">
                        {plural(filteredSongs.length, 'Chart')}
                        <StatusFilter
                            archived={archivedSongs}
                            hasArchive={can.archive}
                            hasDownloadState={can.sync}
                            onChange={setStatus}
                            songs={songs}
                            value={status}
                        />
                    </h3>
                    <div className="flex w-full flex-1 flex-col gap-2 sm:w-auto sm:flex-row">
                        <div className="flex w-full flex-1 gap-2 sm:w-auto">
                            <Input
                                aria-label="Search songs"
                                autoCapitalize="off"
                                autoComplete="off"
                                autoCorrect="off"
                                className="flex-1"
                                icon={<MagnifyingGlassIcon aria-hidden="true" className="h-5 w-5 text-gray-400" />}
                                onChange={(e) => setSearchQuery(e.target.value)}
                                placeholder="Search songs..."
                                size="sm"
                                spellCheck="false"
                                type="text"
                                value={searchQuery}
                            />
                        </div>
                        <div className="flex items-center">
                            <ViewOptionsDropdown
                                groupByAlbum={groupByAlbum}
                                onCollapseAll={() => setCollapse({ byDefault: true, overrides: {} })}
                                onExpandAll={() => setCollapse({ byDefault: false, overrides: {} })}
                                onGroupByAlbumChange={(group) => {
                                    // Grouping always starts with every album open.
                                    if (group) setCollapse({ byDefault: false, overrides: {} })
                                    setGroupByAlbum(group)
                                }}
                                onSortChange={setSort}
                                onSortDescChange={setSortDesc}
                                sort={sort}
                                sortDesc={sortDesc}
                            />
                        </div>
                    </div>
                </div>
                <AdvancedFilter filter={advancedFilter} key={filterResets} onChange={setAdvancedFilter} />
                {filteredSongs.length === 0 && archivedMatchCount > 0 && (
                    <div className="border-t border-gray-200 bg-sky-50 px-4 py-3 text-sm text-sky-800 dark:border-gray-700 dark:bg-sky-900/20 dark:text-sky-300 sm:px-6">
                        No active charts match your search.{' '}
                        <button
                            className="font-semibold underline hover:no-underline"
                            onClick={() => setStatus('archived')}
                            type="button"
                        >
                            Show {archivedMatchCount} archived {archivedMatchCount === 1 ? 'match' : 'matches'}
                        </button>
                    </div>
                )}
                {rowActions && (
                    <SongTable
                        actions={rowActions}
                        allowBulkEdit={can.editSongs}
                        collapse={collapse}
                        filteredSongs={filteredSongs}
                        groupByAlbum={groupByAlbum}
                        loading={loading}
                        onBulkSaved={() => void reload()}
                        onPageChange={setCurrentPage}
                        onToggleAlbum={handleToggleAlbum}
                        page={page}
                        viewSongs={showArchived ? archivedSongs : songs}
                    />
                )}
            </div>
            <EditLibraryModal library={library} onClose={() => setEditModalOpen(false)} open={editModalOpen} />
            <EditSongModal
                libraryID={id}
                onClose={() => setEditingID('')}
                onUpdated={reload}
                open={!!songToEdit}
                song={songToEdit}
            />
        </div>
    )
}

// Keyed by id so switching libraries starts from fresh state instead of resetting it field by field.
const LibraryDetailsPage: FC = () => {
    const { id = '' } = useParams<{ id: string }>()
    return <LibraryDetails id={id} key={id} />
}

export default LibraryDetailsPage
