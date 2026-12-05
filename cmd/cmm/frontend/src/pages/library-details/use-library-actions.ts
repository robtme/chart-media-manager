import {
    ArrowDownTrayIcon,
    ArrowPathIcon,
    ArrowUpTrayIcon,
    BoltIcon,
    ClipboardDocumentIcon,
    CloudArrowDownIcon,
    FolderOpenIcon,
    MinusCircleIcon,
    PencilIcon,
    QueueListIcon,
    SparklesIcon,
    TrashIcon,
} from '@heroicons/react/24/outline'
import { ComponentType, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { useAppContext } from '@context/app/context'
import { confirm } from '@utils/confirm'
import { ErrorCode } from '@utils/errors'
import { confirmDeleteLibrary } from '@utils/libraries'
import { plural } from '@utils/plural'
import { Cleanup } from '@utils/use-cleanup'
import { useLatest } from '@utils/use-latest'
import { useRun } from '@utils/use-run'
import { useToast } from '@utils/use-toast'
import {
    DeleteAllArchivedSongs,
    DeleteLibrary,
    ExportLibraryManifest,
    GenerateLibraryDifficulties,
    GetShareURL,
    ImportLibraryManifest,
    IndexLibrary,
    OrganizeLibrary,
    RemoveLibraryGeneratedDifficulties,
    RestoreAllArchived,
    ShareLibrary,
    StopSharing,
    StopSync,
    SyncLibrary,
    UpdateLibrary,
} from '@wails/cmd/cmm/app'
import { ProgressEvent } from '@wails/cmd/cmm/models'
import * as model from '@wails/pkg/model/models'

export type Action = {
    busy?: boolean
    // busyClass animates the icon while the action runs, e.g. "animate-spin".
    busyClass?: string
    danger?: boolean
    disabled?: boolean
    icon: ComponentType<{ className?: string }>
    iconClass?: string
    label: string
    onClick: () => void
    // separator draws a divider above the item.
    separator?: boolean
}

// inProgress keeps a run's panel up across navigation. A finished count never counts: the final event
// can arrive after the run's call resolves and clears it, which would leave the panel stuck.
const inProgress = (progress?: ProgressEvent) => !!progress && progress.current < progress.total

type LibraryActionsOptions = {
    can: model.LibraryCapabilities
    cleanup: Cleanup
    id: string
    isServer: boolean
    library: model.Library | null
    onEdit: () => void
    reload: () => Promise<boolean>
}

// useLibraryActions holds the library-wide actions of the library page's menu and their busy state.
export const useLibraryActions = ({ can, cleanup, id, isServer, library, onEdit, reload }: LibraryActionsOptions) => {
    const navigate = useNavigate()
    const toast = useToast()
    const run = useRun()
    const {
        difficultyProgress,
        refreshLibraries,
        restoreProgress,
        setDifficultyProgress,
        setRestoreProgress,
        setSyncProgress,
        syncProgress,
    } = useAppContext()
    const [indexing, setIndexing] = useState(false)
    const [syncing, setSyncing] = useState(false)
    const [organizing, setOrganizing] = useState(false)
    const [sharing, setSharing] = useState(false)
    const [restoring, setRestoring] = useState(false)
    const [exportingManifest, setExportingManifest] = useState(false)
    const [importingManifest, setImportingManifest] = useState(false)
    const [deletingArchived, setDeletingArchived] = useState(false)
    const [changingDifficulties, setChangingDifficulties] = useState<'' | 'generate' | 'remove'>('')
    const [shareURL, setShareURL] = useState('')
    const [sharingModalOpen, setSharingModalOpen] = useState(false)

    // Any library's link: this device's, or its server's.
    const shareURLCall = useLatest()
    useEffect(() => {
        void shareURLCall.run(() => GetShareURL(id), { failure: 'Failed to load share URL', onResult: setShareURL })
    }, [id, library?.serverLibrary?.shared, shareURLCall])

    // withProgress clears a run's stale progress before it starts and once it ends.
    const withProgress = async (
        setProgress: (libraryID: string, progress: ProgressEvent | null) => void,
        action: () => Promise<unknown>
    ) => {
        setProgress(id, null)
        await action()
        setProgress(id, null)
    }

    const handleRestoreAllArchived = async () => {
        const question =
            'Are you sure you want to restore all archived songs to the library? This will move them back to the original library folder and re-index.'
        if (!(await confirm('Restore All Archived', question))) return

        await withProgress(setRestoreProgress, () =>
            run(() => RestoreAllArchived(id), {
                failure: 'Failed to restore archived songs',
                setBusy: setRestoring,
                success: 'All archived songs restored',
            })
        )
        void reload()
    }

    const handleDeleteAllArchived = async () => {
        const question = isServer
            ? 'Are you sure you want to PERMANENTLY delete all archived songs on the server? This removes them for everyone connected to the server and cannot be undone.'
            : 'Are you sure you want to PERMANENTLY delete all archived songs? This will delete the files from disk and cannot be undone.'
        if (!(await confirm('Delete All Archived', question, 'warning'))) return

        await run(() => DeleteAllArchivedSongs(id), {
            failure: 'Failed to delete archived songs',
            setBusy: setDeletingArchived,
            success: 'All archived songs deleted',
        })
        void reload()
    }

    const handleIndex = async () => {
        const ok = await run(() => IndexLibrary(id), {
            failure: 'Indexing failed',
            setBusy: setIndexing,
            success: 'Indexing complete',
        })
        if (ok) void reload()
    }

    const handleSync = async () => {
        // A stopped sync isn't a failure.
        const stopped = (_: string, code?: ErrorCode) => code === 'canceled'

        await withProgress(setSyncProgress, () =>
            run(() => SyncLibrary(id, false), {
                failure: 'Sync failed',
                // A sync that would empty the library asks first.
                onError: async (message, code) => {
                    if (stopped(message, code)) return true
                    if (code !== 'syncDeletesAll') return false

                    const question =
                        'This sync will delete ALL local songs in this library. Are you sure you want to continue?'
                    if (await confirm('Sync Warning', question, 'warning')) {
                        await run(() => SyncLibrary(id, true), {
                            failure: 'Sync failed',
                            onError: stopped,
                            success: 'Sync complete',
                        })
                    }
                    return true
                },
                setBusy: setSyncing,
                success: 'Sync complete',
            })
        )
        void reload()
    }

    const handleStopSync = () => run(() => StopSync(id), { failure: 'Failed to stop sync', success: 'Sync stopped' })

    const handleDelete = async () => {
        if (!library || !(await confirmDeleteLibrary(library))) return

        const ok = await run(
            async () => {
                await DeleteLibrary(id)
                await refreshLibraries()
            },
            { failure: 'Failed to delete library' }
        )
        if (ok) void navigate('/library')
    }

    const handleLibraryDifficulties = async (change: 'generate' | 'remove') => {
        const generate = change === 'generate'
        const where = isServer ? ' on the server and in your downloaded copies' : ''
        const question = generate
            ? `Generate the missing Hard, Medium and Easy parts from Expert for every song lacking them${where}? Songs generated before are regenerated with the current generator.`
            : `Remove every difficulty Chart Media Manager generated in this library${where}? Hand-charted difficulties are kept.`
        if (!(await confirm(generate ? 'Generate Missing Difficulties' : 'Remove Generated Difficulties', question)))
            return

        await withProgress(setDifficultyProgress, () =>
            run(() => (generate ? GenerateLibraryDifficulties(id) : RemoveLibraryGeneratedDifficulties(id)), {
                failure: generate ? 'Failed to generate difficulties' : 'Failed to remove generated difficulties',
                setBusy: (busy) => setChangingDifficulties(busy ? change : ''),
                success: generate ? 'Missing difficulties generated' : 'Generated difficulties removed',
            })
        )
        void reload()
    }

    const handleOrganize = async () => {
        const question =
            'Are you sure you want to organize your songs? This will rename the folders on disk based on your organization pattern.'
        if (!(await confirm('Organize Songs', question))) return

        const ok = await run(() => OrganizeLibrary(id), {
            failure: 'Failed to organize library',
            setBusy: setOrganizing,
            success: 'Library organized',
        })
        if (ok) void reload()
    }

    const handleImportManifest = () =>
        run(
            async () => {
                const result = await ImportLibraryManifest(id)
                if (!result) return

                const skipped = [
                    [result.present, 'already in the library or queued'],
                    [result.blocked, 'blocklisted'],
                    [result.noOrigin, "only on the owner's machine"],
                    [result.unmet, 'below your requirements'],
                ]
                    .filter(([count]) => count)
                    .map(([count, why]) => `${count} ${why}`)
                toast.success(
                    `Queued ${plural(result.queued, 'song')} for download${skipped.length ? `; skipped ${skipped.join(', ')}` : ''}`
                )
            },
            { failure: 'Failed to import manifest', setBusy: setImportingManifest }
        )

    const handleExportManifest = () =>
        run(
            async () => {
                if (await ExportLibraryManifest(id)) toast.success('Manifest exported')
            },
            { failure: 'Failed to export manifest', setBusy: setExportingManifest }
        )

    const handleShare = async () => {
        if (!shareURL) {
            setSharingModalOpen(true)
            return
        }

        const ok = await run(() => StopSharing(id), {
            failure: 'Failed to stop sharing',
            setBusy: setSharing,
            success: 'Library sharing stopped',
        })
        if (ok) setShareURL('')
        // Edit Library saves from the context's copy, so it must see sharing stopped.
        void refreshLibraries()
    }

    const handleCopyShareURL = async () => {
        try {
            await navigator.clipboard.writeText(shareURL)
            toast.success('Share URL copied to clipboard')
        } catch {
            toast.error(`Couldn't copy the share URL: ${shareURL}`, 10000)
        }
    }

    const handleConfirmShare = async (ip: string, port: number) => {
        if (!library) return
        setSharingModalOpen(false)

        await run(
            async () => {
                await UpdateLibrary(new model.Library({ ...library, ip, port }))

                const url = await ShareLibrary(id)
                setShareURL(url)
                // After sharing, so the context's copy (which Edit Library saves from) carries it.
                void refreshLibraries()

                const hint = `You may need to port forward (TCP ${port}) and swap the local IP for your public IP if sharing outside your network.`
                try {
                    await navigator.clipboard.writeText(url)
                    toast.success(`Library shared and URL copied to clipboard. ${hint}`, 10000)
                } catch {
                    toast.success(`Library shared. URL: ${url}. ${hint}`, 10000)
                }
            },
            { failure: 'Failed to share library', setBusy: setSharing }
        )
    }

    const syncActive = syncing || inProgress(syncProgress[id])
    const restoreActive = restoring || inProgress(restoreProgress[id])
    const difficultiesActive = !!changingDifficulties || inProgress(difficultyProgress[id])

    const actions: Action[] = [
        ...(can.cleanup
            ? [
                  {
                      busy: cleanup.scanning,
                      busyClass: 'animate-pulse',
                      disabled: cleanup.scanning,
                      icon: SparklesIcon,
                      label: cleanup.scanning ? 'Scanning...' : 'Cleanup Library',
                      onClick: () => void cleanup.scan(),
                  },
              ]
            : []),
        { icon: PencilIcon, label: 'Edit Library', onClick: onEdit },
        ...(can.download
            ? [
                  {
                      busy: syncActive,
                      busyClass: 'animate-bounce',
                      disabled: syncActive,
                      icon: CloudArrowDownIcon,
                      label: syncActive ? 'Downloading...' : 'Download All',
                      onClick: () => void handleSync(),
                  },
              ]
            : []),
        ...(can.organize
            ? [
                  {
                      busy: organizing,
                      busyClass: 'animate-pulse',
                      disabled: organizing,
                      icon: FolderOpenIcon,
                      label: organizing ? 'Organizing...' : 'Organize Songs',
                      onClick: () => void handleOrganize(),
                  },
              ]
            : []),
        ...(can.editSongs
            ? [
                  {
                      busy: changingDifficulties === 'generate',
                      busyClass: 'animate-pulse',
                      disabled: difficultiesActive,
                      icon: QueueListIcon,
                      label: changingDifficulties === 'generate' ? 'Generating...' : 'Generate Difficulties',
                      onClick: () => void handleLibraryDifficulties('generate'),
                  },
                  {
                      busy: changingDifficulties === 'remove',
                      busyClass: 'animate-pulse',
                      disabled: difficultiesActive,
                      icon: MinusCircleIcon,
                      label: changingDifficulties === 'remove' ? 'Removing...' : 'Remove Generated',
                      onClick: () => void handleLibraryDifficulties('remove'),
                  },
              ]
            : []),
        ...(can.archive
            ? [
                  {
                      busy: restoring,
                      busyClass: 'animate-spin',
                      disabled: restoring || deletingArchived,
                      icon: ArrowPathIcon,
                      label: restoring ? 'Restoring...' : 'Restore All Archived',
                      onClick: () => void handleRestoreAllArchived(),
                  },
                  {
                      busy: deletingArchived,
                      busyClass: 'animate-pulse',
                      danger: true,
                      disabled: restoring || deletingArchived,
                      icon: TrashIcon,
                      label: deletingArchived ? 'Deleting...' : 'Delete All Archived',
                      onClick: () => void handleDeleteAllArchived(),
                      separator: true,
                  },
              ]
            : []),
        {
            danger: true,
            icon: TrashIcon,
            label: 'Delete Library',
            onClick: () => void handleDelete(),
            separator: !can.archive,
        },
    ]

    // shareActions is the Share menu: sharing, its link and the manifest.
    const shareActions: Action[] = [
        ...(shareURL
            ? [
                  {
                      icon: ClipboardDocumentIcon,
                      label: 'Copy Share URL',
                      onClick: () => void handleCopyShareURL(),
                  },
              ]
            : []),
        ...(can.share
            ? [
                  {
                      busy: sharing,
                      busyClass: 'animate-pulse',
                      disabled: sharing,
                      icon: BoltIcon,
                      iconClass: shareURL ? 'text-green-500' : 'text-sky-400',
                      label: sharing ? 'Sharing...' : shareURL ? 'Stop Sharing' : 'Share Library',
                      onClick: () => void handleShare(),
                  },
                  {
                      busy: exportingManifest,
                      busyClass: 'animate-pulse',
                      disabled: exportingManifest,
                      icon: ArrowUpTrayIcon,
                      label: exportingManifest ? 'Exporting...' : 'Export Manifest',
                      onClick: () => void handleExportManifest(),
                  },
              ]
            : []),
        ...(can.addSongs
            ? [
                  {
                      busy: importingManifest,
                      busyClass: 'animate-pulse',
                      disabled: importingManifest,
                      icon: ArrowDownTrayIcon,
                      label: importingManifest ? 'Importing...' : 'Import Manifest',
                      onClick: () => void handleImportManifest(),
                  },
              ]
            : []),
    ]
    return {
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
    }
}
