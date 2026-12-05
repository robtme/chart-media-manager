import { ArrowRightIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'
import { useNavigate } from 'react-router-dom'

import { Badge } from '@components/common/badge'
import { ChartArt } from '@components/common/chart-art'
import { ChartSummary } from '@components/common/chart-summary'
import { LoadingState } from '@components/common/loading-state'
import { resultKey } from '@utils/downloads'
import * as model from '@wails/pkg/model/models'

import { Card, CardAction } from './card'
import { timeAgo } from './time-ago'

const newChartsShown = 6

type NewChartsCardProps = {
    lastVisit: number
    latest: model.SearchResult[] | null
    latestFailed: boolean
    onPick: (chart: model.SearchResult) => void
}

export const NewChartsCard: FC<NewChartsCardProps> = ({ lastVisit, latest, latestFailed, onPick }) => {
    const navigate = useNavigate()
    const newCount = lastVisit && latest ? latest.filter((chart) => chart.sortValue > lastVisit).length : 0

    return (
        <Card
            action={
                <CardAction onClick={() => void navigate('/chorus')}>
                    Browse all <ArrowRightIcon aria-hidden="true" className="h-4 w-4" />
                </CardAction>
            }
            title={
                <span className="flex items-center gap-2">
                    New charts
                    {newCount > 0 && <Badge variant="sky">{newCount} since your last visit</Badge>}
                </span>
            }
        >
            {latest === null && !latestFailed && <LoadingState message="Loading the latest charts..." />}
            {latestFailed && (
                <p className="text-sm text-gray-500 dark:text-gray-400">Couldn&apos;t reach Chorus or RhythmVerse.</p>
            )}
            {latest && (
                <ul className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3">
                    {latest.slice(0, newChartsShown).map((chart) => (
                        // The art's preview button can't nest in the card's button, so the button stretches over the
                        // card with ::before and the art sits above it.
                        <li
                            className="group/preview relative flex items-start gap-3 rounded-lg border border-gray-200 p-3 transition duration-75 hover:border-sky-400 hover:ring-2 hover:ring-sky-400/30 dark:border-gray-700 dark:hover:border-sky-500"
                            key={resultKey(chart)}
                        >
                            <ChartArt className="h-14 w-14" preview={chart} url={chart.albumArtURL} />
                            <button
                                className="flex min-w-0 flex-1 items-start gap-3 text-left before:absolute before:inset-0 before:rounded-lg focus:outline-hidden focus-visible:before:ring-2 focus-visible:before:ring-sky-500"
                                onClick={() => {
                                    onPick(chart)
                                }}
                                type="button"
                            >
                                <ChartSummary
                                    chart={chart}
                                    meta={
                                        <>
                                            {chart.charter && chart.sortValue > 1_000_000_000 && ' · '}
                                            {chart.sortValue > 1_000_000_000 && timeAgo(chart.sortValue)}
                                        </>
                                    }
                                />
                                {chart.sortValue > lastVisit && lastVisit > 0 && (
                                    <span
                                        aria-label="New"
                                        className="mt-1.5 h-2 w-2 shrink-0 rounded-full bg-sky-500"
                                    />
                                )}
                            </button>
                        </li>
                    ))}
                </ul>
            )}
        </Card>
    )
}
