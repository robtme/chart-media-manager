import { SparklesIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'
import { useNavigate } from 'react-router-dom'

import { LoadingState } from '@components/common/loading-state'
import { useAppContext } from '@context/app/context'
import { Cleanup } from '@utils/use-cleanup'
import * as model from '@wails/pkg/model/models'

import { Card, CardAction } from './card'

// libraryColors colours each library by its place in the library list, not its size, so a library keeps
// its colour as counts change. The order is checked for colour-blind separation in light and dark; any
// library past it is grouped as "other".
const libraryColors = [
    'bg-sky-500 dark:bg-sky-600',
    'bg-rose-500',
    'bg-violet-500',
    'bg-amber-500 dark:bg-amber-600',
    'bg-emerald-500 dark:bg-emerald-600',
]
const otherColor = 'bg-gray-300 dark:bg-gray-500'

type LibraryCardProps = {
    cleanup: Cleanup
    onRetry: () => Promise<boolean>
    stats: model.DashboardStats | null
    statsFailed: boolean
}

export const LibraryCard: FC<LibraryCardProps> = ({ cleanup, onRetry, stats, statsFailed }) => {
    const navigate = useNavigate()
    const { libraries } = useAppContext()
    const totalSongs = stats?.totalSongs ?? 0
    const share = (count: number) => (totalSongs ? (count / totalSongs) * 100 : 0)
    const libraryRows = libraries
        .map((lib, i) => ({ color: libraryColors[i] ?? otherColor, count: stats?.songsByLibrary?.[lib.id] ?? 0, lib }))
        .sort((a, b) => b.count - a.count)
    const others = libraryRows.filter((row) => row.color === otherColor)
    const segments = [
        ...libraryRows
            .filter((row) => row.color !== otherColor)
            .map((row) => ({ color: row.color, count: row.count, label: row.lib.name })),
        {
            color: otherColor,
            count: others.reduce((n, row) => n + row.count, 0),
            label: `${others.length} other ${others.length === 1 ? 'library' : 'libraries'}`,
        },
    ].filter((segment) => segment.count > 0)

    return (
        <Card
            action={
                <CardAction disabled={cleanup.scanning} onClick={() => void cleanup.scan()}>
                    <SparklesIcon aria-hidden="true" className={`h-4 w-4 ${cleanup.scanning ? 'animate-pulse' : ''}`} />
                    {cleanup.scanning ? 'Checking...' : 'Check for issues'}
                </CardAction>
            }
            className="lg:col-span-2"
            title="Your library"
        >
            {stats ? (
                <>
                    <div className="flex flex-wrap items-end justify-between gap-4">
                        <div>
                            <p className="text-3xl font-semibold tabular-nums text-gray-900 dark:text-gray-100">
                                {totalSongs.toLocaleString()}
                            </p>
                            <p className="text-sm text-gray-500 dark:text-gray-400">songs across all your libraries</p>
                        </div>
                        <dl className="flex gap-6 text-right">
                            <div>
                                <dt className="label-caps">Libraries</dt>
                                <dd className="text-lg font-semibold tabular-nums text-gray-900 dark:text-gray-100">
                                    {stats.totalLibraries}
                                </dd>
                            </div>
                            <div>
                                <dt className="label-caps">Archived</dt>
                                <dd className="text-lg font-semibold tabular-nums text-gray-900 dark:text-gray-100">
                                    {stats.archivedSongs.toLocaleString()}
                                </dd>
                            </div>
                        </dl>
                    </div>

                    {/* Each library's share of the songs. The rows below name every colour, so it's never read by
                  colour alone. */}
                    {segments.length > 0 && (
                        <div aria-hidden="true" className="mt-4 flex h-2.5 gap-0.5 overflow-hidden rounded-full">
                            {segments.map((segment) => (
                                <div
                                    className={`min-w-1 ${segment.color}`}
                                    key={segment.label}
                                    style={{ width: `${share(segment.count)}%` }}
                                    title={`${segment.label}: ${segment.count.toLocaleString()} songs (${Math.round(share(segment.count))}%)`}
                                />
                            ))}
                        </div>
                    )}

                    <ul className="mt-3">
                        {libraryRows.map(({ color, count, lib }) => (
                            <li key={lib.id}>
                                <button
                                    className="group -mx-2 flex w-[calc(100%+1rem)] items-center gap-3 rounded-md px-2 py-1.5 text-left text-sm hover:bg-gray-50 dark:hover:bg-gray-700/40"
                                    onClick={() => void navigate(`/library/${lib.id}`)}
                                    type="button"
                                >
                                    <span aria-hidden="true" className={`h-2.5 w-2.5 shrink-0 rounded-full ${color}`} />
                                    <span className="min-w-0 flex-1 truncate font-medium text-gray-900 group-hover:text-sky-600 dark:text-gray-100 dark:group-hover:text-sky-400">
                                        {lib.name}
                                    </span>
                                    <span className="text-xs capitalize text-gray-400 dark:text-gray-500">
                                        {lib.type}
                                    </span>
                                    <span className="w-16 text-right tabular-nums text-gray-900 dark:text-gray-100">
                                        {count.toLocaleString()}
                                    </span>
                                    <span className="w-10 text-right text-xs tabular-nums text-gray-400 dark:text-gray-500">
                                        {Math.round(share(count))}%
                                    </span>
                                </button>
                            </li>
                        ))}
                        {libraries.length === 0 && (
                            <li className="py-2 text-sm text-gray-500 dark:text-gray-400">
                                Add a library from the sidebar to get started.
                            </li>
                        )}
                    </ul>
                </>
            ) : statsFailed ? (
                <p className="text-sm text-gray-500 dark:text-gray-400">
                    Couldn&apos;t load stats.{' '}
                    <button
                        className="font-medium text-sky-600 hover:underline dark:text-sky-400"
                        onClick={() => void onRetry()}
                        type="button"
                    >
                        Retry
                    </button>
                </p>
            ) : (
                <LoadingState />
            )}
        </Card>
    )
}
