import {
    ArrowPathIcon,
    CloudArrowDownIcon,
    FolderOpenIcon,
    LockOpenIcon,
    PencilSquareIcon,
    TrashIcon,
} from '@heroicons/react/24/outline'
import { LockClosedIcon } from '@heroicons/react/24/solid'
import { FC } from 'react'

import { AlbumArt } from '@components/common/album-art'
import { FilterLink } from '@components/common/filter-link'
import { IconButton, iconButtonGray, iconButtonRed, iconButtonSky } from '@components/common/icon-button'
import { InstrumentIcons } from '@components/common/instrument-icons'
import { RichText } from '@components/common/rich-text'
import { items } from '@utils/bindings'
import { stripTags } from '@utils/rich-text'
import * as model from '@wails/pkg/model/models'

export type SongRowActions = {
    downloadingIDs: Record<string, boolean>
    library: model.Library
    onDelete: (song: model.Song) => void
    onDeleteArchived: (song: model.Song) => void
    onDownload: (song: model.Song) => void
    onEdit: (song: model.Song) => void
    // onFilter narrows the table to an artist, or to one of their albums.
    onFilter: (filter: { album?: string; artist: string }) => void
    onOpenInBrowser: (directory: string) => void
    onRestore: (song: model.Song) => void
    onToggleAllowlist: (song: model.Song) => void
    restoring: boolean
    showArchived: boolean
}

type SongRowProps = {
    groupByAlbum: boolean
    rowClassName: string
    song: model.Song
} & SongRowActions

export const SongRow: FC<SongRowProps> = ({
    downloadingIDs,
    groupByAlbum,
    library,
    onDelete,
    onDeleteArchived,
    onDownload,
    onEdit,
    onFilter,
    onOpenInBrowser,
    onRestore,
    onToggleAllowlist,
    restoring,
    rowClassName,
    showArchived,
    song,
}) => {
    const can = library.capabilities
    const downloading = !!downloadingIDs[song.id]
    // A remote library's downloaded copy can be deleted, though the next sync downloads it again.
    const canDelete = can.deleteSongs || song.downloaded
    const deleteLabel = {
        [model.LibraryType.$zero]: 'Delete song',
        [model.LibraryType.LibraryLocal]: 'Delete song',
        [model.LibraryType.LibraryRemote]: 'Delete local copy',
        [model.LibraryType.LibraryServer]: 'Delete song (on server)',
    }[library.type]
    // Grouped by album, the group header already names the artist and album, so only the year shows.
    const showArtist = !groupByAlbum && !!song.artist
    const showAlbum = !groupByAlbum && !!song.album
    const year = song.year?.trim()
    const allowlistButton = can.cleanup && (
        <IconButton
            className={
                song.allowlisted
                    ? 'bg-green-50 text-green-600 hover:text-green-700 dark:bg-green-900/20 dark:text-green-400 dark:hover:text-green-300'
                    : iconButtonGray
            }
            icon={song.allowlisted ? LockClosedIcon : LockOpenIcon}
            label={song.allowlisted ? 'Allowlisted: cleanup never archives it' : 'Allowlist (protect from cleanup)'}
            onClick={() => onToggleAllowlist(song)}
        />
    )

    return (
        <tr className={`group/preview ${rowClassName}`}>
            <td className="whitespace-nowrap py-2 pl-4 pr-3 sm:pl-6">
                <AlbumArt
                    icon={song.icon}
                    libraryID={library.id}
                    preview={{ album: song.album, artist: song.artist, title: song.name }}
                    songID={song.id}
                />
            </td>
            {/* The name over "artist · album", as music apps do. w-full with max-w-0 gives the cell the spare width
          and lets it truncate to fit, so a long name can't stretch the table. Grouped by album, the header
          already says the artist and album. */}
            <td className="w-full max-w-0 px-3 py-2">
                <div
                    className="truncate text-sm font-medium text-gray-900 dark:text-gray-100"
                    title={stripTags(song.name)}
                >
                    <RichText text={song.name} />
                </div>
                {(showArtist || showAlbum || year) && (
                    <div
                        className="truncate text-xs text-gray-500 dark:text-gray-400"
                        title={stripTags(
                            [showArtist && song.artist, showAlbum && song.album, year].filter(Boolean).join(' · ')
                        )}
                    >
                        {showArtist && (
                            <FilterLink
                                label={`Show only ${stripTags(song.artist)}`}
                                onClick={() => onFilter({ artist: song.artist })}
                            >
                                <RichText text={song.artist} />
                            </FilterLink>
                        )}
                        {showArtist && showAlbum && ' · '}
                        {showAlbum && (
                            <FilterLink
                                label={`Show only ${stripTags(song.album)}`}
                                onClick={() => onFilter({ album: song.album, artist: song.artist })}
                            >
                                <RichText text={song.album} />
                            </FilterLink>
                        )}
                        {year && (showArtist || showAlbum) && ' · '}
                        {year && <span className="text-gray-400 dark:text-gray-500">{year}</span>}
                    </div>
                )}
            </td>
            <td className="whitespace-nowrap py-2 pl-3 pr-8">
                {song.instruments && Object.keys(song.instruments).length > 0 ? (
                    <InstrumentIcons
                        generated={items(song.generated)}
                        instruments={song.instruments as Record<string, string[]>}
                    />
                ) : (
                    <span className="text-[10px] font-medium italic text-gray-400">
                        {song.hasNotesMid ? 'N/A' : 'No Data'}
                    </span>
                )}
            </td>
            <td className="whitespace-nowrap px-3 py-2 text-xs text-gray-500 dark:text-gray-400">
                <div className="max-w-48 truncate" title={stripTags(song.charter || 'Unknown')}>
                    <RichText text={song.charter || 'Unknown'} />
                </div>
            </td>
            <td className="whitespace-nowrap py-2 pl-3 pr-4 text-right text-sm font-medium sm:pr-6">
                <div className="flex items-center justify-end gap-1">
                    {showArchived ? (
                        <>
                            {allowlistButton}
                            <IconButton
                                className={iconButtonSky}
                                icon={ArrowPathIcon}
                                iconClassName={restoring ? 'animate-spin' : ''}
                                label="Restore to library"
                                onClick={() => onRestore(song)}
                            />
                            <IconButton
                                className={iconButtonRed}
                                icon={TrashIcon}
                                label="Delete permanently"
                                onClick={() => onDeleteArchived(song)}
                            />
                        </>
                    ) : (
                        <>
                            {can.download && !song.downloaded && (
                                <IconButton
                                    className={iconButtonSky}
                                    disabled={downloading}
                                    icon={CloudArrowDownIcon}
                                    iconClassName={downloading ? 'animate-bounce' : ''}
                                    label="Download to library"
                                    onClick={() => onDownload(song)}
                                />
                            )}
                            {allowlistButton}
                            {/* Songs only a server or remote holds have no folder on this device. */}
                            {!!song.directory && (
                                <IconButton
                                    className={iconButtonGray}
                                    icon={FolderOpenIcon}
                                    label="Open in file browser"
                                    onClick={() => onOpenInBrowser(song.directory)}
                                />
                            )}
                            {can.editSongs && (
                                <IconButton
                                    className={iconButtonSky}
                                    icon={PencilSquareIcon}
                                    label="Edit song"
                                    onClick={() => onEdit(song)}
                                />
                            )}
                            {canDelete && (
                                <IconButton
                                    className={iconButtonRed}
                                    icon={TrashIcon}
                                    label={deleteLabel}
                                    onClick={() => onDelete(song)}
                                />
                            )}
                        </>
                    )}
                </div>
            </td>
        </tr>
    )
}
