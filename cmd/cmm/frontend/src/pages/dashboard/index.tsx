import { ArrowRightIcon } from '@heroicons/react/24/outline'
import { FC, useCallback, useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { CleanupResults } from '@components/common/cleanup-results'
import { RichText } from '@components/common/rich-text'
import { useDownloadQueue } from '@context/download-queue/context'
import { load, save } from '@utils/storage'
import { useCleanup } from '@utils/use-cleanup'
import { useLatest } from '@utils/use-latest'
import { GetDashboardStats, LatestCharts } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { Card, CardAction } from './card'
import { DownloadDialog } from './download-dialog'
import { LibraryCard } from './library-card'
import { NewChartsCard } from './new-charts-card'
import { RecentSongsCard } from './recent-songs-card'

// lastVisitKey remembers when the dashboard was last opened, in unix seconds, to count what's new since.
const lastVisitKey = 'dashboardLastVisit'

const Dashboard: FC = () => {
    const navigate = useNavigate()
    const { queue } = useDownloadQueue()
    const [stats, setStats] = useState<model.DashboardStats | null>(null)
    const [latest, setLatest] = useState<model.SearchResult[] | null>(null)
    const [statsFailed, setStatsFailed] = useState(false)
    const [latestFailed, setLatestFailed] = useState(false)
    // Read once, before this visit is recorded below.
    const [lastVisit] = useState(() => Number(load(lastVisitKey)) || 0)
    const [pendingChart, setPendingChart] = useState<model.SearchResult | null>(null)
    const [downloadOpen, setDownloadOpen] = useState(false)
    const statsCall = useLatest()
    const latestCall = useLatest()

    const loadStats = useCallback(
        () =>
            statsCall.run(GetDashboardStats, {
                failure: 'Failed to load stats',
                onError: () => setStatsFailed(true),
                onResult: (res) => {
                    setStatsFailed(false)
                    setStats(res)
                },
            }),
        [statsCall]
    )

    useEffect(() => {
        void loadStats()
    }, [loadStats])

    // Each finished download reloads the stats, so the song shows in Recently added straight away. Only a
    // rise counts; clearing the queue just resets the baseline.
    const completedDownloads = queue.filter((job) => job.status === model.DownloadStatus.DownloadStatusCompleted).length
    const seenCompleted = useRef(completedDownloads)
    useEffect(() => {
        if (completedDownloads > seenCompleted.current) void loadStats()
        seenCompleted.current = completedDownloads
    }, [completedDownloads, loadStats])

    useEffect(() => {
        void latestCall.run(() => LatestCharts({ libraryID: '', page: 1 }, false), {
            onError: () => setLatestFailed(true),
            // Blocked charts are broken ones cleanup archived, so they aren't worth suggesting.
            onResult: (res) => setLatest((res?.results ?? []).filter((chart) => !chart.blocked)),
        })

        // Without storage, every visit just counts nothing as new.
        save(lastVisitKey, String(Math.floor(Date.now() / 1000)))
    }, [latestCall])

    // A check covers every library at once, each server library checked on its server with this app's rules.
    const cleanup = useCleanup([], () => void loadStats())

    const activeDownloads = queue.filter((job) => job.active)
    return (
        <div className="space-y-6">
            <NewChartsCard
                lastVisit={lastVisit}
                latest={latest}
                latestFailed={latestFailed}
                onPick={(chart) => {
                    setPendingChart(chart)
                    setDownloadOpen(true)
                }}
            />

            {activeDownloads.length > 0 && (
                <Card
                    action={
                        <CardAction onClick={() => void navigate('/queue')}>
                            View queue <ArrowRightIcon aria-hidden="true" className="h-4 w-4" />
                        </CardAction>
                    }
                    title={`Downloading ${activeDownloads.length}`}
                >
                    <ul className="space-y-3">
                        {activeDownloads.slice(0, 4).map((job) => (
                            <li className="truncate text-sm text-gray-900 dark:text-gray-100" key={job.id}>
                                <RichText text={job.name} />
                            </li>
                        ))}
                    </ul>
                </Card>
            )}

            <div className="grid grid-cols-1 gap-6 lg:grid-cols-3">
                <LibraryCard cleanup={cleanup} onRetry={loadStats} stats={stats} statsFailed={statsFailed} />
                <RecentSongsCard stats={stats} statsFailed={statsFailed} />
            </div>

            <CleanupResults
                archiveLabel="Archive All"
                cleanup={cleanup}
                description="These songs fail your cleanup rules or are duplicates, and will be archived."
                title="Library check"
            />
            <DownloadDialog chart={pendingChart} onClose={() => setDownloadOpen(false)} open={downloadOpen} />
        </div>
    )
}

export default Dashboard
