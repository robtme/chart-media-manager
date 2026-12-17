import { Disclosure, DisclosureButton, DisclosurePanel } from '@headlessui/react'
import {
    ArrowDownTrayIcon,
    ChevronRightIcon,
    ClockIcon,
    CloudArrowDownIcon,
    ExclamationTriangleIcon,
    MusicalNoteIcon,
    QuestionMarkCircleIcon,
    QueueListIcon,
    TagIcon,
    UserIcon,
    UsersIcon,
} from '@heroicons/react/24/outline'
import { StarIcon } from '@heroicons/react/24/solid'
import { ComponentType, FC } from 'react'

import { Badge } from '@components/common/badge'
import { ChartArt } from '@components/common/chart-art'
import { FilterLink } from '@components/common/filter-link'
import { InstrumentIcons } from '@components/common/instrument-icons'
import { PreviewButton } from '@components/common/preview-button'
import { RichText } from '@components/common/rich-text'
import { SourceLogo } from '@components/common/source-logo'
import { queueKey, resultKey } from '@utils/downloads'
import { plural } from '@utils/plural'
import { songLabel, stripTags } from '@utils/rich-text'
import { collapsePanel } from '@utils/transitions'
import * as model from '@wails/pkg/model/models'

export type SearchField = 'album' | 'artist' | 'charter'

// formatLength renders a song length in seconds as minutes and seconds.
const formatLength = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`

type ResultCardProps = {
    disabled: boolean
    onDownload: (song: model.SearchResult) => void
    // onSearch looks for more charts with the same artist, album or charter.
    onSearch: (field: SearchField, value: string) => void
    queued: boolean
    song: model.SearchResult
}

// MetaProps' hint replaces the value as its tooltip, and takes the pointer back so the tooltip shows.
type MetaProps = {
    hint?: string
    icon: ComponentType<{ className?: string }>
    label: string
    onClick?: () => void
    value: string
}

const Meta: FC<MetaProps> = ({ hint, icon: Icon, label, onClick, value }) => (
    <div className="flex max-w-[18rem] items-center truncate text-[11px] text-gray-500 dark:text-gray-400">
        <Icon aria-hidden="true" className="mr-1 h-3 w-3 shrink-0" />
        <span className="mr-1 font-medium text-gray-700 dark:text-gray-300">{label}:</span>
        {onClick ? (
            <span className="truncate">
                {/* The card's content lets clicks through to the download button; links take them back. */}
                <FilterLink className="pointer-events-auto" label={`Search for ${stripTags(value)}`} onClick={onClick}>
                    <RichText text={value} />
                </FilterLink>
            </span>
        ) : (
            <span className={`truncate ${hint ? 'pointer-events-auto' : ''}`} title={hint ?? stripTags(value)}>
                <RichText text={value} />
            </span>
        )}
    </div>
)

// The reason shows as a native tooltip and is read out by screen readers.
const StatusIcon: FC<{ song: model.SearchResult }> = ({ song }) => {
    if (song.matchesRequirements) {
        return <MusicalNoteIcon aria-hidden="true" className="h-4 w-4 shrink-0 text-sky-500" />
    }

    const Icon = song.isUnknown ? QuestionMarkCircleIcon : ExclamationTriangleIcon

    return (
        <span className="pointer-events-auto" title={song.reason}>
            <Icon
                aria-hidden="true"
                className={`h-4 w-4 shrink-0 ${song.isUnknown ? 'text-gray-400' : 'text-amber-500'}`}
            />
            {song.reason && <span className="sr-only">{song.reason}</span>}
        </span>
    )
}

// The whole card downloads: a transparent button covers it, and the content above lets clicks through to it,
// except for the artist, album and charter links. Buttons can't nest, hence the layering.
export const ResultCard: FC<ResultCardProps> = ({ disabled, onDownload, onSearch, queued, song }) => {
    const clickable = !queued && !disabled
    const sources = [...new Set(song.listings.map((listing) => listing.source))]
    const onlyChorus = sources.every((source) => source === model.Source.SourceChorus)

    return (
        <div
            className={`shimmer group group/preview border bg-white shadow-xs dark:bg-gray-800 sm:rounded-xl ${
                song.matchesRequirements || song.isUnknown
                    ? 'border-gray-200 dark:border-gray-700'
                    : 'border-amber-200 bg-amber-50/30 dark:border-amber-900/50 dark:bg-amber-900/10'
            } ${clickable ? 'hover:border-sky-300 hover:bg-sky-50/50 dark:hover:border-sky-700 dark:hover:bg-sky-900/10' : ''} ${queued ? 'opacity-50' : ''}`}
            data-disabled={!clickable || undefined}
        >
            {/* rx matches rounded-xl's corner, measured at the middle of the border. */}
            <svg aria-hidden="true" className="shimmer-edge">
                <rect height="100%" pathLength={100} rx={11.5} width="100%" />
            </svg>
            <button
                aria-label={`${queued ? 'Queued' : 'Download'} ${songLabel(song.artist, song.title)}`}
                className="absolute inset-0 rounded-xl focus:outline-hidden focus-visible:ring-2 focus-visible:ring-sky-500 disabled:cursor-default"
                disabled={!clickable}
                onClick={() => onDownload(song)}
                type="button"
            />
            <div className="pointer-events-none relative flex items-center justify-between gap-4 p-3">
                <ChartArt className="h-16 w-16" url={song.albumArtURL} />
                <div className="min-w-0 flex-1">
                    <div className="mb-1 flex items-center gap-2">
                        <StatusIcon song={song} />
                        <h4
                            className="flex-1 truncate text-sm font-bold text-gray-900 dark:text-gray-100"
                            title={stripTags(song.title)}
                        >
                            <RichText text={song.title} />
                            {sources.map((source, i) => (
                                <span
                                    className={`${i ? 'ml-1' : 'ml-2'} inline-flex items-center`}
                                    key={source}
                                    title={source}
                                >
                                    <SourceLogo source={source} />
                                </span>
                            ))}
                            {song.blocked && (
                                <span className="ml-2" title={`Cleanup archived this chart as broken: ${song.blocked}`}>
                                    <Badge variant="red">Blocked</Badge>
                                </span>
                            )}
                            {song.duplicate && (
                                <span className="ml-2">
                                    <Badge
                                        variant={song.duplicate === model.DuplicateKind.DuplicateExact ? 'red' : 'sky'}
                                    >
                                        {song.duplicate === model.DuplicateKind.DuplicateExact
                                            ? 'Exact Duplicate'
                                            : 'Partial Duplicate'}
                                    </Badge>
                                </span>
                            )}
                        </h4>
                        {song.sourcePriority !== 0 && (
                            <div
                                className="pointer-events-auto flex items-center rounded-sm border border-amber-200 bg-amber-50 px-1.5 py-0.5 shadow-xs dark:border-amber-800 dark:bg-amber-900/30"
                                title={`Source Priority: ${song.sourcePriority}`}
                            >
                                <StarIcon aria-hidden="true" className="mr-1 h-3 w-3 text-amber-500" />
                                <span className="text-[10px] font-bold text-amber-700 dark:text-amber-400">
                                    {song.sourcePriority}
                                </span>
                            </div>
                        )}
                    </div>
                    <div className="flex flex-wrap gap-x-3 gap-y-0.5">
                        {song.artist && (
                            <Meta
                                icon={UserIcon}
                                label="Artist"
                                onClick={() => onSearch('artist', song.artist)}
                                value={song.artist}
                            />
                        )}
                        {song.album && (
                            <Meta
                                icon={TagIcon}
                                label="Album"
                                onClick={() => onSearch('album', song.album)}
                                value={song.album}
                            />
                        )}
                        {song.charter && (
                            <Meta
                                icon={UsersIcon}
                                label="Charter"
                                onClick={() => onSearch('charter', song.charter)}
                                value={song.charter}
                            />
                        )}
                        {song.songLength > 0 && (
                            <Meta icon={ClockIcon} label="Length" value={formatLength(song.songLength)} />
                        )}
                        <Meta
                            hint={onlyChorus ? "Chorus doesn't supply this information" : undefined}
                            icon={ArrowDownTrayIcon}
                            label="Downloads"
                            value={onlyChorus ? 'N/A' : song.downloads.toLocaleString()}
                        />
                    </div>

                    <div className="mt-2 flex flex-wrap gap-1">
                        <InstrumentIcons instruments={(song.instruments ?? {}) as Record<string, string[]>} />
                    </div>
                </div>

                <span
                    aria-hidden="true"
                    className={`inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border border-gray-200 px-3 text-xs font-medium dark:border-gray-600 ${clickable ? 'text-gray-600 group-hover:border-sky-300 group-hover:bg-sky-50 group-hover:text-sky-700 dark:text-gray-300 dark:group-hover:border-sky-700 dark:group-hover:bg-sky-900/40 dark:group-hover:text-sky-300' : queued ? 'text-gray-600 dark:text-gray-300' : 'text-gray-400 dark:text-gray-500'}`}
                >
                    {queued ? <QueueListIcon className="h-4 w-4" /> : <CloudArrowDownIcon className="h-4 w-4" />}
                    {queued ? 'Sent to Queue' : 'Download'}
                </span>
            </div>
            {/* p-3 puts the art 12px in, so the preview overlay sits exactly over it. */}
            <PreviewButton className="absolute left-3 top-1/2 h-16 w-16 -translate-y-1/2 rounded-md" song={song} />
        </div>
    )
}

type ResultGroupProps = Omit<ResultCardProps, 'queued'> & {
    queued: Set<string>
}

// ResultGroup shows a song's recommended chart, with its other charts in a panel that slides open below.
// queued holds the queueKey of each result already queued.
export const ResultGroup: FC<ResultGroupProps> = ({ queued, song, ...props }) => {
    const others = song.others ?? []

    return (
        <Disclosure as="div">
            <ResultCard {...props} queued={queued.has(queueKey(song))} song={song} />
            {others.length > 0 && (
                <>
                    <div className="mt-1 ml-3 flex flex-wrap items-center gap-x-2 text-sm">
                        <span
                            className="inline-flex items-center gap-1 text-gray-500 dark:text-gray-400"
                            title="Picked the way cleanup keeps duplicates: not blocked, meets your requirements, hand-charted, best ranked, then the most difficulties"
                        >
                            <StarIcon aria-hidden="true" className="h-3.5 w-3.5 text-sky-500" />
                            Recommended out of {others.length + 1} charts
                        </span>
                        <span aria-hidden="true" className="text-gray-300 dark:text-gray-600">
                            ·
                        </span>
                        <DisclosureButton className="group flex items-center gap-1 rounded-sm py-1 text-sky-600 hover:text-sky-700 focus:outline-hidden data-focus:ring-2 data-focus:ring-sky-500 dark:text-sky-400">
                            <ChevronRightIcon
                                aria-hidden="true"
                                className="h-4 w-4 transition-transform duration-200 group-data-open:rotate-90 motion-reduce:transition-none"
                            />
                            {plural(others.length, 'other chart')}
                        </DisclosureButton>
                    </div>
                    <DisclosurePanel className={collapsePanel} transition>
                        {/* The padding keeps the cards' borders and hover edge from being clipped. */}
                        <div className="overflow-hidden p-px">
                            <div className="mt-1 ml-3 grid gap-2 border-l-2 border-gray-200 pl-3 dark:border-gray-700">
                                {others.map((other) => (
                                    <ResultCard
                                        {...props}
                                        key={resultKey(other)}
                                        queued={queued.has(queueKey(other))}
                                        song={other}
                                    />
                                ))}
                            </div>
                        </div>
                    </DisclosurePanel>
                </>
            )}
        </Disclosure>
    )
}
