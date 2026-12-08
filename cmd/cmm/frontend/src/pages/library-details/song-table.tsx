import { CheckIcon, ChevronRightIcon, PencilIcon, XMarkIcon } from '@heroicons/react/24/outline'
import { FC, ReactNode, useState } from 'react'

import { Button } from '@components/common/button'
import { Input } from '@components/common/input'
import { LoadingState } from '@components/common/loading-state'
import { pageSize, Pagination } from '@components/common/pagination'
import { RichText } from '@components/common/rich-text'
import { stripTags } from '@utils/rich-text'
import { useRun } from '@utils/use-run'
import { UpdateSong } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { AlbumGroup, albumGroup, CollapseState, isCollapsed } from './song-filters'
import { SongRow, SongRowActions } from './song-row'

type SongTableProps = {
    actions: SongRowActions
    allowBulkEdit: boolean
    collapse: CollapseState
    filteredSongs: model.Song[]
    groupByAlbum: boolean
    loading: boolean
    onBulkSaved: () => void
    onPageChange: (page: number) => void
    onToggleAlbum: (key: string) => void
    page: number
    // viewSongs is the current view's songs before the search, so a bulk edit covers a whole album.
    viewSongs: model.Song[]
}

type BulkEdit = {
    album: string
    artist: string
    group: AlbumGroup
}

// Artist and album share the Song column with the name, or come from the album group header.
const columns = ['Song', 'Instruments', 'Charter']

export const SongTable: FC<SongTableProps> = ({
    actions,
    allowBulkEdit,
    collapse,
    filteredSongs,
    groupByAlbum,
    loading,
    onBulkSaved,
    onPageChange,
    onToggleAlbum,
    page,
    viewSongs,
}) => {
    const run = useRun()
    const [bulk, setBulk] = useState<BulkEdit | null>(null)
    const [bulkSaving, setBulkSaving] = useState(false)

    const colSpan = columns.length + 2
    const totalPages = Math.ceil(filteredSongs.length / pageSize)
    const pageSongs = filteredSongs.slice((page - 1) * pageSize, page * pageSize)

    const handleSaveBulkEdit = async (edit: BulkEdit) => {
        const ok = await run(
            async () => {
                const groupSongs = viewSongs.filter((s) => albumGroup(s).key === edit.group.key)
                // One at a time: each update is its own write transaction and song.ini rewrite.
                for (const song of groupSongs) {
                    await UpdateSong(
                        actions.library.id,
                        new model.Song({ ...song, album: edit.album, artist: edit.artist })
                    )
                }
            },
            { failure: 'Failed to update songs', setBusy: setBulkSaving }
        )
        // Some songs may have been saved before a failure, so the lists reload either way.
        onBulkSaved()
        if (!ok) return

        setBulk(null)
    }

    // expandedKey is the group the user last opened. Table rows can't animate their height, so its rows fade in instead.
    const [expandedKey, setExpandedKey] = useState('')

    const rows: ReactNode[] = []
    let lastKey = ''
    let afterHeader = false

    for (const song of pageSongs) {
        const group = albumGroup(song)
        const collapsed = isCollapsed(collapse, group.key)

        if (groupByAlbum && group.key !== lastKey) {
            lastKey = group.key
            afterHeader = true

            rows.push(
                <tr
                    className="border-t border-gray-200 transition-colors dark:border-gray-700"
                    key={`header-${group.key}`}
                >
                    <th
                        className="bg-gray-100 py-1.5 pl-4 pr-3 text-left text-xs font-semibold text-gray-900 transition-colors dark:bg-gray-700/50 dark:text-gray-100 sm:pl-6"
                        colSpan={colSpan}
                        scope="colgroup"
                    >
                        <div className="flex w-full items-center justify-between pr-4">
                            <button
                                aria-expanded={!collapsed}
                                className="flex flex-1 items-center text-left hover:text-sky-700 dark:hover:text-sky-300"
                                onClick={() => {
                                    if (collapsed) setExpandedKey(group.key)
                                    onToggleAlbum(group.key)
                                }}
                                type="button"
                            >
                                <ChevronRightIcon
                                    aria-hidden="true"
                                    className={`mr-2 h-4 w-4 shrink-0 transition-transform duration-200 motion-reduce:transition-none ${
                                        collapsed ? '' : 'rotate-90'
                                    }`}
                                />
                                <span className="min-w-0 truncate" title={stripTags(group.label)}>
                                    <RichText text={group.artist || 'Unknown Artist'} /> -{' '}
                                    <RichText text={group.album || 'Unknown Album'} />
                                </span>
                            </button>
                            {allowBulkEdit && (
                                <button
                                    aria-label={`Bulk edit ${stripTags(group.label)}`}
                                    className="text-gray-400 transition-colors hover:text-sky-600 dark:hover:text-sky-400"
                                    onClick={() => setBulk({ album: group.album, artist: group.artist, group })}
                                    title="Bulk Edit Album/Artist"
                                    type="button"
                                >
                                    <PencilIcon aria-hidden="true" className="h-3 w-3" />
                                </button>
                            )}
                        </div>
                    </th>
                </tr>
            )

            if (bulk?.group.key === group.key) {
                rows.push(
                    <tr
                        className="border-t border-gray-200 bg-sky-50 transition-colors dark:border-gray-700 dark:bg-sky-900/20"
                        key={`bulk-${group.key}`}
                    >
                        <td className="py-2 pl-4 pr-4 sm:pl-6" colSpan={colSpan}>
                            <div className="flex items-end gap-3">
                                <div className="grid flex-1 grid-cols-2 gap-2">
                                    <Input
                                        label="New Artist"
                                        labelClassName="label-caps"
                                        onChange={(e) => setBulk({ ...bulk, artist: e.target.value })}
                                        size="sm"
                                        value={bulk.artist}
                                    />
                                    <Input
                                        label="New Album"
                                        labelClassName="label-caps"
                                        onChange={(e) => setBulk({ ...bulk, album: e.target.value })}
                                        size="sm"
                                        value={bulk.album}
                                    />
                                </div>
                                <Button
                                    aria-label="Save bulk edit"
                                    icon={<CheckIcon aria-hidden="true" className="h-5 w-5" />}
                                    loading={bulkSaving}
                                    onClick={() => void handleSaveBulkEdit(bulk)}
                                    size="sm"
                                />
                                <Button
                                    aria-label="Cancel bulk edit"
                                    icon={<XMarkIcon aria-hidden="true" className="h-5 w-5" />}
                                    onClick={() => setBulk(null)}
                                    size="sm"
                                    variant="secondary"
                                />
                            </div>
                        </td>
                    </tr>
                )
            }
        }

        if (!groupByAlbum || !collapsed) {
            rows.push(
                <SongRow
                    {...actions}
                    groupByAlbum={groupByAlbum}
                    key={song.id || song.directory}
                    rowClassName={`border-t transition-colors hover:bg-sky-50 dark:hover:bg-sky-900/20 ${
                        afterHeader ? 'border-gray-300 dark:border-gray-600' : 'border-gray-200 dark:border-gray-700'
                    } ${groupByAlbum && group.key === expandedKey ? 'motion-safe:animate-fade-in-up' : ''}`}
                    song={song}
                />
            )
            afterHeader = false
        }
    }

    return (
        <>
            <div className="overflow-x-auto border-t border-gray-200 dark:border-gray-700">
                {/* Fixed layout keeps the song column as wide on every page; the min width scrolls a narrow window
                    instead of crushing it. */}
                <table className="w-full min-w-[52rem] table-fixed divide-y divide-gray-300 dark:divide-gray-700">
                    <colgroup>
                        <col className="w-20" />
                        <col />
                        <col className="w-44" />
                        <col className="w-40" />
                        <col className="w-44" />
                    </colgroup>
                    <thead className="sticky top-0 z-10 bg-gray-50 transition-colors dark:bg-gray-800/50">
                        <tr>
                            <th className="label-caps py-2 pl-4 pr-3 text-left sm:pl-6" scope="col">
                                <span className="sr-only">Art</span>
                            </th>
                            {columns.map((column) => (
                                <th className="label-caps px-3 py-2 text-left" key={column} scope="col">
                                    {column}
                                </th>
                            ))}
                            <th className="relative py-2 pl-3 pr-4 sm:pr-6" scope="col">
                                <span className="sr-only">Actions</span>
                            </th>
                        </tr>
                    </thead>
                    <tbody
                        className="divide-y divide-gray-200 bg-white transition-colors dark:divide-gray-700 dark:bg-gray-800"
                        key={groupByAlbum ? 'grouped' : 'ungrouped'}
                    >
                        {loading && filteredSongs.length === 0 ? (
                            <tr>
                                <td className="px-4 py-6" colSpan={colSpan}>
                                    <LoadingState message="Loading songs..." />
                                </td>
                            </tr>
                        ) : (
                            rows
                        )}
                    </tbody>
                </table>
            </div>

            <Pagination
                currentPage={page}
                itemsPerPage={pageSize}
                onPageChange={onPageChange}
                totalItems={filteredSongs.length}
                totalPages={totalPages}
            />
        </>
    )
}
