import { FC } from 'react'
import { useNavigate } from 'react-router-dom'

import { AlbumArt } from '@components/common/album-art'
import { LoadingState } from '@components/common/loading-state'
import { RichText } from '@components/common/rich-text'
import { useAppContext } from '@context/app/context'
import { items } from '@utils/bindings'
import * as model from '@wails/pkg/model/models'

import { Card } from './card'
import { timeAgo } from './time-ago'

type RecentSongsCardProps = {
    // stats is null until the stats load, or when they failed.
    stats: model.DashboardStats | null
    statsFailed: boolean
}

export const RecentSongsCard: FC<RecentSongsCardProps> = ({ stats, statsFailed }) => {
    const navigate = useNavigate()
    const { libraries } = useAppContext()
    const libraryByID = new Map(libraries.map((lib) => [lib.id, lib]))

    return (
        <Card title="Recently added">
            {stats && items(stats.recentSongs).length > 0 ? (
                <ul className="space-y-3">
                    {items(stats.recentSongs).map((song) => (
                        // Stretched like the new charts cards above, so the art's preview button needn't nest.
                        <li className="group/preview relative flex items-center gap-3" key={song.id}>
                            {/* Songs not downloaded here come from a remote or server catalog, so their art does too. */}
                            <AlbumArt
                                icon={song.icon}
                                libraryID={song.libraryID}
                                preview={{ album: song.album, artist: song.artist, title: song.name }}
                                songID={song.id}
                            />
                            <button
                                className="group/link min-w-0 flex-1 text-left before:absolute before:inset-0 focus:outline-hidden focus-visible:before:rounded-md focus-visible:before:ring-2 focus-visible:before:ring-sky-500"
                                onClick={() =>
                                    void navigate(`/library/${song.libraryID}?search=${encodeURIComponent(song.name)}`)
                                }
                                type="button"
                            >
                                <span className="block">
                                    <span className="flex items-baseline gap-2">
                                        <span className="min-w-0 flex-1 truncate text-sm font-medium text-gray-900 group-hover/link:text-sky-600 dark:text-gray-100 dark:group-hover/link:text-sky-400">
                                            <RichText text={song.name} />
                                        </span>
                                        <span className="shrink-0 text-xs text-gray-400 dark:text-gray-500">
                                            {timeAgo(new Date(song.addedAt).getTime() / 1000)}
                                        </span>
                                    </span>
                                    <span className="block truncate text-xs text-gray-500 dark:text-gray-400">
                                        <RichText text={song.artist} /> ·{' '}
                                        {libraryByID.get(song.libraryID)?.name ?? 'Unknown library'}
                                    </span>
                                </span>
                            </button>
                        </li>
                    ))}
                </ul>
            ) : stats ? (
                <p className="text-sm text-gray-500 dark:text-gray-400">Songs you add will show up here.</p>
            ) : statsFailed ? (
                <p className="text-sm text-gray-500 dark:text-gray-400">Couldn&apos;t load stats.</p>
            ) : (
                <LoadingState />
            )}
        </Card>
    )
}
