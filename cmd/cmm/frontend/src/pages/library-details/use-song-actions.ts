import { Dispatch, SetStateAction, useRef, useState } from 'react'

import { confirm } from '@utils/confirm'
import { songLabel } from '@utils/rich-text'
import { Cleanup } from '@utils/use-cleanup'
import { useRun } from '@utils/use-run'
import { DeleteSong, DownloadRemoteSong, OpenInFileBrowser, RestoreSong, SetSongAllowlisted } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { SongRowActions } from './song-row'

type SongActionsOptions = {
    cleanup: Cleanup
    id: string
    library: model.Library | null
    onEdit: (song: model.Song) => void
    // onFilter narrows the table to the filter given.
    onFilter: (filter: model.SongFilter) => void
    reload: () => Promise<boolean>
    // restoring is whether a library-wide restore runs.
    restoring: boolean
    setArchivedSongs: Dispatch<SetStateAction<model.Song[]>>
    setSongs: Dispatch<SetStateAction<model.Song[]>>
    showArchived: boolean
}

// useSongActions holds the per-song actions of the library page's table and their busy state.
export const useSongActions = ({
    cleanup,
    id,
    library,
    onEdit,
    onFilter,
    reload,
    restoring,
    setArchivedSongs,
    setSongs,
    showArchived,
}: SongActionsOptions) => {
    const run = useRun()
    const type = library?.type
    const isServer = type === model.LibraryType.LibraryServer
    const [downloadingIDs, setDownloadingIDs] = useState<Record<string, boolean>>({})
    const [restoringSong, setRestoringSong] = useState(false)
    // Songs whose allowlist toggle is running: a second click would flip it back mid-way.
    const togglingIDs = useRef(new Set<string>())

    const handleRestoreSong = async (song: model.Song) => {
        const ok = await run(() => RestoreSong(id, song.id), {
            failure: 'Failed to restore song',
            setBusy: setRestoringSong,
            success: 'Song restored to library',
        })
        if (ok) void reload()
    }

    const handleDeleteArchivedSong = async (song: model.Song) => {
        const question = `Are you sure you want to permanently delete "${songLabel(song.artist, song.name)}" from the archive? This cannot be undone.`
        if (!(await confirm('Delete Archived Song', question, 'warning'))) return

        await run(
            async () => {
                await DeleteSong(id, song.id)
                // Updated locally so sequential deletes keep the table position.
                setArchivedSongs((prev) => prev.filter((s) => s.id !== song.id))
            },
            { failure: 'Failed to delete archived song', success: 'Archived song deleted' }
        )
    }

    const handleDownloadSong = async (song: model.Song) => {
        const ok = await run(() => DownloadRemoteSong(id, song), {
            failure: 'Download failed',
            setBusy: (busy) =>
                setDownloadingIDs(({ [song.id]: _done, ...rest }) => (busy ? { ...rest, [song.id]: true } : rest)),
            success: `Downloaded ${songLabel(song.artist, song.name)}`,
        })
        if (ok) void reload()
    }

    const handleDeleteSong = async (song: model.Song) => {
        // A local-only delete in a synced server library would be undone by the next sync.
        const name = songLabel(song.artist, song.name)
        const question = isServer
            ? `Are you sure you want to delete "${name}"? This will permanently delete the song from the server, for everyone.`
            : type === model.LibraryType.LibraryRemote
              ? `Are you sure you want to delete your copy of "${name}"? Its folder is removed from your disk; the song stays on the remote library, and the next sync downloads it again.`
              : `Are you sure you want to delete "${name}"? This will permanently delete the song and its folder from your disk.`
        if (!(await confirm('Delete Song', question, 'warning'))) return

        await run(
            async () => {
                await DeleteSong(id, song.id)
                // A remote library's song stays in its catalog, now undownloaded, so the list reloads.
                if (!library?.capabilities.deleteSongs) return reload()
                // Updated locally so sequential deletes keep the table position.
                setSongs((prev) => prev.filter((s) => s.id !== song.id))
            },
            { failure: 'Failed to delete song', success: 'Song deleted' }
        )
    }

    const handleToggleAllowlist = async (song: model.Song) => {
        if (togglingIDs.current.has(song.id)) return
        togglingIDs.current.add(song.id)

        try {
            const ok = await run(() => SetSongAllowlisted(id, song.id, !song.allowlisted), {
                failure: 'Failed to update allowlist',
            })
            if (!ok) return

            // The allowlist changed either way; only the cleanup preview is stale if this fails.
            await Promise.all([
                reload(),
                run(() => cleanup.reflectAllowlist(song.id), { failure: 'Failed to update the cleanup preview' }),
            ])
        } finally {
            togglingIDs.current.delete(song.id)
        }
    }

    const handleOpenInBrowser = (directory: string) =>
        run(() => OpenInFileBrowser(directory), { failure: 'Failed to open folder' })

    const rowActions: SongRowActions | null = library && {
        downloadingIDs,
        library,
        onDelete: (song) => void handleDeleteSong(song),
        onDeleteArchived: (song) => void handleDeleteArchivedSong(song),
        onDownload: (song) => void handleDownloadSong(song),
        onEdit,
        onFilter: (filter) => onFilter(model.SongFilter.createFrom(filter)),
        onOpenInBrowser: (directory) => void handleOpenInBrowser(directory),
        onRestore: (song) => void handleRestoreSong(song),
        onToggleAllowlist: (song) => void handleToggleAllowlist(song),
        restoring: restoring || restoringSong,
        showArchived,
    }

    return rowActions
}
