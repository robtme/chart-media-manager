import { ArrowPathIcon } from '@heroicons/react/24/outline'
import { FC, useState } from 'react'

import { items } from '@utils/bindings'
import { Cleanup } from '@utils/use-cleanup'
import * as model from '@wails/pkg/model/models'

import { Button } from './button'
import { LoadingState } from './loading-state'
import { Modal } from './modal'
import { ModalFooter } from './modal-footer'
import { RichText } from './rich-text'

type LibrarySummary = {
    duplicateCount: number
    invalidDifficultyCount: number
    totalToMove: number
    totalValidSongs: number
}

const summarizeScan = (results: model.ScanResults): LibrarySummary => {
    const songsToArchive = items(results.songsToArchive)

    return {
        duplicateCount: songsToArchive.filter((s) => s.duplicate).length,
        invalidDifficultyCount: items(results.invalidSongs).length,
        totalToMove: songsToArchive.length,
        totalValidSongs: items(results.validSongs).length,
    }
}

type ScanSummaryProps = {
    archiveButtonText?: string
    cleaning: boolean
    onArchiveAll: () => void
    onViewResults: () => void
    scanning: boolean
    summary: LibrarySummary | null
    title?: string
}

const ScanSummary: FC<ScanSummaryProps> = ({
    archiveButtonText = 'Archive Songs',
    cleaning,
    onArchiveAll,
    onViewResults,
    scanning,
    summary,
    title = 'Scan Summary',
}) => {
    if (scanning && !summary) {
        return (
            <div className="card mb-6">
                <LoadingState message={title} submessage="Checking for duplicates and invalid charts..." />
            </div>
        )
    }

    if (!summary) return null

    const tiles = [
        { label: 'Valid Songs', value: summary.totalValidSongs },
        { label: 'Duplicates', value: summary.duplicateCount },
        { label: 'Invalid Diffs', value: summary.invalidDifficultyCount },
        { label: 'To Move', value: summary.totalToMove },
    ]

    return (
        <div className="card mb-6 p-4 sm:p-6">
            <div className="mb-4 flex items-center justify-between">
                <h3 className="text-md font-medium text-gray-900 dark:text-gray-100">{title}</h3>
                {scanning && (
                    <div
                        className="flex animate-pulse items-center text-xs font-medium text-sky-600 dark:text-sky-400"
                        role="status"
                    >
                        <ArrowPathIcon aria-hidden="true" className="mr-1.5 h-4 w-4 animate-spin" />
                        Scan in progress...
                    </div>
                )}
            </div>
            <dl className="grid grid-cols-2 gap-4 sm:grid-cols-4">
                {tiles.map((tile) => (
                    <div
                        className="rounded-xl border border-gray-100 bg-white px-4 py-4 dark:border-gray-600 dark:bg-gray-700 sm:px-5 sm:py-5"
                        key={tile.label}
                    >
                        <dt className="truncate text-xs font-medium text-gray-500 dark:text-gray-400">{tile.label}</dt>
                        <dd className="text-xl font-semibold text-gray-900 dark:text-gray-100">{tile.value}</dd>
                    </div>
                ))}
            </dl>
            <div className="mt-4 flex gap-2">
                <Button
                    className="flex-1"
                    disabled={summary.totalToMove === 0}
                    onClick={onViewResults}
                    variant="secondary"
                >
                    View Results
                </Button>
                <Button
                    className="flex-1"
                    disabled={summary.totalToMove === 0}
                    loading={cleaning}
                    onClick={onArchiveAll}
                    variant="danger"
                >
                    {cleaning ? 'Archiving...' : archiveButtonText}
                </Button>
            </div>
        </div>
    )
}

type ScanResultsModalProps = {
    archiving: boolean
    description?: string
    onArchive: () => void
    onClose: () => void
    open: boolean
    songsToArchive: model.Song[]
    title?: string
}

const ScanResultsModal: FC<ScanResultsModalProps> = ({
    archiving,
    description = 'The following songs will be moved to the archive folder.',
    onArchive,
    onClose,
    open,
    songsToArchive,
    title = 'Archive Preview',
}) => (
    <Modal
        description={description}
        footer={
            <ModalFooter
                confirmLabel="Archive All"
                confirmVariant="danger"
                loading={archiving}
                loadingLabel="Archiving..."
                onCancel={onClose}
                onConfirm={onArchive}
            />
        }
        onClose={onClose}
        open={open}
        size="4xl"
        title={title}
    >
        <div className="max-h-96 overflow-auto rounded-lg border border-gray-200 dark:border-gray-700">
            <table className="min-w-full divide-y divide-gray-300 dark:divide-gray-700">
                <thead className="sticky top-0 bg-gray-50 dark:bg-gray-800">
                    <tr>
                        <th className="label-caps px-3 py-2 text-left" scope="col">
                            Song
                        </th>
                        <th className="label-caps px-3 py-2 text-left" scope="col">
                            Reason
                        </th>
                    </tr>
                </thead>
                <tbody className="divide-y divide-gray-200 bg-white dark:divide-gray-700 dark:bg-gray-800">
                    {/* Server results carry no directory and unindexed songs no ID, so the position keeps keys unique; the
              list is read-only and never reorders. */}
                    {songsToArchive.map((song, i) => (
                        <tr key={`${song.libraryID}:${song.id || song.directory}:${i}`}>
                            <td className="whitespace-nowrap px-3 py-2 text-sm text-gray-900 dark:text-gray-100">
                                <RichText text={song.artist} /> - <RichText text={song.name} />
                            </td>
                            <td className="whitespace-nowrap px-3 py-2 text-sm text-gray-500 dark:text-gray-400">
                                {song.moveReason}
                            </td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    </Modal>
)

type CleanupResultsProps = {
    archiveLabel?: string
    cleanup: Cleanup
    // description explains the preview's list of songs.
    description?: string
    title?: string
}

// CleanupResults shows a cleanup's scan: a summary, and a preview of the songs it would archive.
export const CleanupResults: FC<CleanupResultsProps> = ({ archiveLabel, cleanup, description, title }) => {
    const [previewOpen, setPreviewOpen] = useState(false)

    const archive = async () => {
        if (await cleanup.archive()) setPreviewOpen(false)
    }

    return (
        <>
            <ScanSummary
                archiveButtonText={archiveLabel}
                cleaning={cleanup.archiving}
                onArchiveAll={() => void archive()}
                onViewResults={() => setPreviewOpen(true)}
                scanning={cleanup.scanning}
                summary={cleanup.results ? summarizeScan(cleanup.results) : null}
                title={title}
            />
            <ScanResultsModal
                archiving={cleanup.archiving}
                description={description}
                onArchive={() => void archive()}
                onClose={() => setPreviewOpen(false)}
                open={previewOpen && !!cleanup.results}
                songsToArchive={cleanup.songsToArchive}
                title={title}
            />
        </>
    )
}
