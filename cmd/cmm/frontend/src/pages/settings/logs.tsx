import { ArrowPathIcon, Bars3Icon, MagnifyingGlassIcon, TrashIcon } from '@heroicons/react/24/outline'
import { FC, Fragment, useCallback, useEffect, useMemo, useState } from 'react'

import { Button } from '@components/common/button'
import { EmptyState } from '@components/common/empty-state'
import { Input } from '@components/common/input'
import { LoadingState } from '@components/common/loading-state'
import { pageSize, Pagination } from '@components/common/pagination'
import { items } from '@utils/bindings'
import { confirm } from '@utils/confirm'
import { useLatest } from '@utils/use-latest'
import { useRun } from '@utils/use-run'
import { ClearLogs, FindLogs } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { LogLine } from './log-line'
import { LogsFilter } from './logs-filter'

// fetchLimit caps the log entries one fetch returns.
const fetchLimit = 1000

// dayLabel names the day a run of entries belongs to, e.g. "Today" or "Thu, 23 Oct".
const dayLabel = (date: Date) => {
    const days = Math.round((new Date().setHours(0, 0, 0, 0) - new Date(date).setHours(0, 0, 0, 0)) / 86_400_000)
    if (days === 0) return 'Today'
    if (days === 1) return 'Yesterday'
    return date.toLocaleDateString(undefined, { day: 'numeric', month: 'short', weekday: 'short' })
}

const Logs: FC = () => {
    const run = useRun()
    const [logs, setLogs] = useState<model.Log[]>([])
    const [loading, setLoading] = useState(true)
    const [searchQuery, setSearchQuery] = useState('')
    const [filters, setFilters] = useState(() => new model.LogFilter({ limit: fetchLimit }))
    const [currentPage, setCurrentPage] = useState(1)
    const latest = useLatest()

    const loadLogs = useCallback(
        () =>
            latest.run(() => FindLogs(filters), {
                failure: 'Failed to load logs',
                onResult: (res) => setLogs(items(res)),
                setBusy: setLoading,
            }),
        [filters, latest]
    )

    useEffect(() => {
        void loadLogs()
    }, [loadLogs])

    const filtered = useMemo(() => {
        const q = searchQuery.trim().toLowerCase()
        if (!q) return logs

        return logs.filter((log) =>
            [log.message, log.error, log.level, log.time, ...Object.values(log.fields ?? {})]
                .filter(Boolean)
                .some((s) => String(s).toLowerCase().includes(q))
        )
    }, [logs, searchQuery])

    const totalPages = Math.ceil(filtered.length / pageSize) || 1
    const page = Math.min(currentPage, totalPages)
    const pageLogs = filtered.slice((page - 1) * pageSize, page * pageSize)

    const handleApplyFilters = (filter: model.LogFilter) => {
        setCurrentPage(1)
        setFilters(new model.LogFilter({ ...filter, limit: fetchLimit }))
    }

    const handleClear = async () => {
        if (!(await confirm('Clear Logs', 'Delete every log entry? This cannot be undone.', 'warning'))) return

        if (await run(ClearLogs, { failure: 'Failed to clear logs' })) {
            setLogs([])
            setCurrentPage(1)
        }
    }

    return (
        <div className="space-y-6">
            <div className="card p-6">
                <div className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-center">
                    <Input
                        aria-label="Search logs"
                        autoComplete="off"
                        autoCorrect="off"
                        className="w-full flex-1"
                        icon={<MagnifyingGlassIcon aria-hidden="true" className="h-5 w-5 text-gray-400" />}
                        onChange={(e) => setSearchQuery(e.target.value)}
                        placeholder="Search logs..."
                        spellCheck="false"
                        type="text"
                        value={searchQuery}
                    />

                    <div className="flex items-center gap-2">
                        <Button
                            icon={<ArrowPathIcon aria-hidden="true" className="h-4 w-4" />}
                            loading={loading}
                            onClick={() => void loadLogs()}
                            variant="secondary"
                        >
                            Refresh
                        </Button>

                        <Button
                            icon={<TrashIcon aria-hidden="true" className="h-4 w-4" />}
                            onClick={() => void handleClear()}
                            variant="secondary"
                        >
                            Clear
                        </Button>

                        <LogsFilter onApply={handleApplyFilters} />
                    </div>
                </div>
            </div>

            <div className="card relative min-h-[400px] overflow-hidden">
                {loading && (
                    <div className="absolute inset-0 z-10 flex items-center justify-center bg-white/50 dark:bg-gray-800/50">
                        <LoadingState message="Loading logs..." />
                    </div>
                )}

                <div className="divide-y divide-gray-100 dark:divide-gray-700/60">
                    {pageLogs.map((log, idx) => {
                        const date = new Date(log.time)
                        const day = dayLabel(date)
                        const newDay = idx === 0 || dayLabel(new Date(pageLogs[idx - 1].time)) !== day

                        return (
                            <Fragment key={`${String(log.time)}-${idx}`}>
                                {newDay && (
                                    <div className="label-caps bg-gray-50 px-4 py-1.5 dark:bg-gray-800/80">{day}</div>
                                )}
                                <LogLine date={date} log={log} />
                            </Fragment>
                        )
                    })}
                    {!loading && pageLogs.length === 0 && (
                        <EmptyState
                            description="No logs found matching your criteria."
                            icon={Bars3Icon}
                            title="No logs"
                        />
                    )}
                </div>

                <Pagination
                    currentPage={page}
                    itemsPerPage={pageSize}
                    onPageChange={setCurrentPage}
                    totalItems={filtered.length}
                    totalPages={totalPages}
                />
            </div>
        </div>
    )
}

export default Logs
