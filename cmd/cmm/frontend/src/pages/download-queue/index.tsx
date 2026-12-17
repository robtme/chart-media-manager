import { ArrowDownTrayIcon, ArrowPathIcon, ArrowTopRightOnSquareIcon, TrashIcon } from '@heroicons/react/24/outline'
import { ComponentProps, FC, useState } from 'react'

import { Badge } from '@components/common/badge'
import { Button } from '@components/common/button'
import { ChartArt } from '@components/common/chart-art'
import { EmptyState } from '@components/common/empty-state'
import { pageSize, Pagination } from '@components/common/pagination'
import { RichText } from '@components/common/rich-text'
import { SourceLogo } from '@components/common/source-logo'
import { useDownloadQueue } from '@context/download-queue/context'
import { openExternal } from '@utils/open-external'
import { plural } from '@utils/plural'
import { stripTags } from '@utils/rich-text'
import { useRun } from '@utils/use-run'
import { ClearDownloadQueue, RetryDownloads } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

const statusVariants: Partial<Record<model.DownloadStatus, ComponentProps<typeof Badge>['variant']>> = {
    [model.DownloadStatus.DownloadStatusCleanedUp]: 'purple',
    [model.DownloadStatus.DownloadStatusCompleted]: 'green',
    [model.DownloadStatus.DownloadStatusConverting]: 'sky',
    [model.DownloadStatus.DownloadStatusFailed]: 'red',
    [model.DownloadStatus.DownloadStatusInProgress]: 'sky',
    [model.DownloadStatus.DownloadStatusManual]: 'amber',
}

const columns = ['Song', 'Status', 'Action']

// formatSize renders a download's size in decimal units, as file hosts and browsers show them.
const formatSize = (bytes: number) =>
    bytes >= 999.5e6
        ? `${(bytes / 1e9).toFixed(1)} GB`
        : bytes >= 999.5e3
          ? `${Math.round(bytes / 1e6)} MB`
          : `${Math.max(1, Math.round(bytes / 1e3))} KB`

const DownloadQueue: FC = () => {
    const run = useRun()
    const { queue } = useDownloadQueue()
    const [expandedErrors, setExpandedErrors] = useState<Set<string>>(new Set())
    // Disables the actions while one runs.
    const [busy, setBusy] = useState(false)
    const [page, setPage] = useState(1)

    const toggleError = (id: string) =>
        setExpandedErrors((prev) => {
            const next = new Set(prev)
            if (!next.delete(id)) next.add(id)
            return next
        })
    // Clearing removes every finished job.
    const hasFinished = queue.some((job) => !job.active)

    // The queue shrinks on Clear Finished, so a stale page number is clamped.
    const totalPages = Math.max(1, Math.ceil(queue.length / pageSize))
    const currentPage = Math.min(page, totalPages)
    const pageJobs = queue.slice((currentPage - 1) * pageSize, currentPage * pageSize)

    const failed = queue.filter((job) => job.status === model.DownloadStatus.DownloadStatusFailed)

    const handleRetry = (jobs: model.DownloadJob[]) =>
        run(() => RetryDownloads(jobs.map((j) => j.id)), {
            failure: 'Failed to retry downloads',
            setBusy,
            success: `${plural(jobs.length, 'download')} queued again`,
        })

    const handleClear = () => run(ClearDownloadQueue, { failure: 'Failed to clear the queue', setBusy })

    return (
        <div className="space-y-6">
            <div className="flex justify-end gap-2">
                <Button
                    disabled={failed.length === 0 || busy}
                    icon={<ArrowPathIcon aria-hidden="true" className="h-4 w-4" />}
                    onClick={() => void handleRetry(failed)}
                    size="sm"
                    variant="secondary"
                >
                    Retry Failed{failed.length > 0 && ` (${failed.length})`}
                </Button>
                <Button
                    disabled={!hasFinished || busy}
                    icon={<TrashIcon aria-hidden="true" className="h-4 w-4" />}
                    onClick={() => void handleClear()}
                    size="sm"
                    variant="danger"
                >
                    Clear Finished
                </Button>
            </div>

            <div className="card overflow-hidden">
                <div className="overflow-x-auto">
                    {/* Fixed layout pins every column but the song's, so spare width on a wide window goes to the song
              rather than stretching the progress column. It only applies with an explicit width, hence w-full;
              the min width scrolls a narrow window instead of crushing the song column. */}
                    <table className="w-full min-w-[48rem] table-fixed divide-y divide-gray-300 dark:divide-gray-700">
                        <colgroup>
                            <col />
                            <col className="w-72" />
                            <col className="w-52" />
                        </colgroup>
                        <thead className="sticky top-0 z-10 bg-gray-50 transition-colors dark:bg-gray-800/50">
                            <tr>
                                {columns.map((column, i) => (
                                    <th
                                        className={`label-caps py-2 text-left ${i === 0 ? 'pl-4 pr-3 sm:pl-6' : 'px-3'}`}
                                        key={column}
                                        scope="col"
                                    >
                                        {column}
                                    </th>
                                ))}
                            </tr>
                        </thead>
                        <tbody className="divide-y divide-gray-200 bg-white transition-colors dark:divide-gray-700 dark:bg-gray-800">
                            {queue.length === 0 ? (
                                <tr>
                                    <td colSpan={columns.length}>
                                        <EmptyState icon={ArrowDownTrayIcon} title="No downloads in queue" />
                                    </td>
                                </tr>
                            ) : (
                                pageJobs.map((job) => {
                                    const link = job.result.manualDownloadURL || job.result.listings[0].downloadURL

                                    return (
                                        <tr key={job.id}>
                                            <td className="py-2.5 pl-4 pr-3 sm:pl-6">
                                                <div className="flex items-center gap-3">
                                                    <ChartArt className="h-10 w-10" url={job.result.albumArtURL} />
                                                    <div className="min-w-0">
                                                        <div
                                                            className="truncate text-sm font-medium text-gray-900 dark:text-white"
                                                            title={stripTags(job.name)}
                                                        >
                                                            <RichText text={job.name} />
                                                        </div>
                                                        <div className="flex items-center gap-1.5 overflow-hidden whitespace-nowrap text-xs text-gray-500 dark:text-gray-400">
                                                            <SourceLogo className="h-3.5 w-3.5" source={job.source} />
                                                            {job.result.listings[0].downloadFormat && (
                                                                <span>
                                                                    Format: {job.result.listings[0].downloadFormat}
                                                                </span>
                                                            )}
                                                            {job.size > 0 && <span>{formatSize(job.size)}</span>}
                                                        </div>
                                                    </div>
                                                </div>
                                            </td>
                                            <td className="px-3 py-2.5">
                                                <Badge variant={statusVariants[job.status]}>
                                                    {job.status.replaceAll('_', ' ')}
                                                </Badge>
                                                {/* Click the message to see it in full; it's selectable, so it can be copied. Only failures
                            are red: a cleaned-up song downloaded fine and was archived by the cleanup rules. */}
                                                {job.message && (
                                                    <button
                                                        aria-expanded={expandedErrors.has(job.id)}
                                                        className={`mt-1 block w-full select-text text-left text-xs ${
                                                            job.status === model.DownloadStatus.DownloadStatusFailed
                                                                ? 'text-red-500 hover:text-red-600 dark:hover:text-red-400'
                                                                : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-300'
                                                        } ${expandedErrors.has(job.id) ? 'whitespace-normal wrap-break-word' : 'truncate'}`}
                                                        onClick={() => toggleError(job.id)}
                                                        title={
                                                            expandedErrors.has(job.id)
                                                                ? 'Click to collapse'
                                                                : 'Click to see it in full'
                                                        }
                                                        type="button"
                                                    >
                                                        {job.message}
                                                    </button>
                                                )}
                                            </td>
                                            {/* Action shows what's next for the job: its download, or a way to get it by hand. */}
                                            <td className="py-2.5 pl-3 pr-4 sm:pr-6">
                                                {job.status === model.DownloadStatus.DownloadStatusManual && link && (
                                                    <Button
                                                        icon={
                                                            <ArrowTopRightOnSquareIcon
                                                                aria-hidden="true"
                                                                className="h-3.5 w-3.5"
                                                            />
                                                        }
                                                        onClick={() => void openExternal(link)}
                                                        size="xs"
                                                    >
                                                        Download manually
                                                    </Button>
                                                )}
                                                {job.status === model.DownloadStatus.DownloadStatusFailed && (
                                                    <div className="flex flex-wrap gap-2">
                                                        <Button
                                                            disabled={busy}
                                                            icon={
                                                                <ArrowPathIcon
                                                                    aria-hidden="true"
                                                                    className="h-3.5 w-3.5"
                                                                />
                                                            }
                                                            onClick={() => void handleRetry([job])}
                                                            size="xs"
                                                        >
                                                            Retry
                                                        </Button>
                                                        {link && (
                                                            <Button
                                                                icon={
                                                                    <ArrowTopRightOnSquareIcon
                                                                        aria-hidden="true"
                                                                        className="h-3.5 w-3.5"
                                                                    />
                                                                }
                                                                onClick={() => void openExternal(link)}
                                                                size="xs"
                                                                variant="secondary"
                                                            >
                                                                Open
                                                            </Button>
                                                        )}
                                                    </div>
                                                )}
                                            </td>
                                        </tr>
                                    )
                                })
                            )}
                        </tbody>
                    </table>
                </div>
            </div>

            <Pagination
                currentPage={currentPage}
                itemsPerPage={pageSize}
                onPageChange={setPage}
                totalItems={queue.length}
                totalPages={totalPages}
            />
        </div>
    )
}

export default DownloadQueue
