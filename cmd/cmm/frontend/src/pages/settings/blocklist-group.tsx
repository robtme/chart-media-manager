import { XMarkIcon } from '@heroicons/react/24/outline'
import { FC, useEffect, useState } from 'react'

import { Badge } from '@components/common/badge'
import { IconButton, iconButtonGray } from '@components/common/icon-button'
import { LoadingState } from '@components/common/loading-state'
import { RichText } from '@components/common/rich-text'
import { useAppContext } from '@context/app/context'
import { items } from '@utils/bindings'
import { songLabel } from '@utils/rich-text'
import { useLatest } from '@utils/use-latest'
import { useRun } from '@utils/use-run'
import { DeleteBlocklistEntry, FindAllBlocklists } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { Group } from './rows'

// BlocklistGroup lists the charts cleanup archived as broken, here and on each connected server; searches
// hide all of them. It isn't part of the settings draft: removing an entry applies at once.
export const BlocklistGroup: FC = () => {
    const run = useRun()
    const { servers } = useAppContext()
    const [blocklist, setBlocklist] = useState<model.Blocklist | null>(null)
    const [failed, setFailed] = useState(false)
    const serverNames = new Map(servers.map((server) => [server.id, server.name]))

    const latest = useLatest()

    // A new server list reloads; the superseded load is dropped, not shown as empty.
    useEffect(() => {
        void latest.run(FindAllBlocklists, {
            failure: 'Failed to load the blocklist',
            onError: () => setFailed(true),
            onResult: (res) => {
                setFailed(false)
                setBlocklist(res)
            },
        })
    }, [latest, servers])

    const entries = blocklist ? items(blocklist.entries) : null
    const unreachable = blocklist?.unavailable ?? []

    const remove = (entry: model.BlocklistEntry) =>
        run(
            async () => {
                await DeleteBlocklistEntry(entry.serverID ?? '', entry.key)
                setBlocklist(
                    (prev) =>
                        prev &&
                        model.Blocklist.createFrom({
                            ...prev,
                            entries: items(prev.entries).filter(
                                (e) => e.serverID !== entry.serverID || e.key !== entry.key
                            ),
                        })
                )
            },
            { failure: 'Failed to remove from the blocklist' }
        )

    return (
        <Group
            description="Charts cleanup archived for broken difficulties, such as identical notes, here or on a connected server. Searches hide them, even after the archive is deleted. Restoring a song, or removing it here, shows it again."
            title="Blocklist"
        >
            {unreachable.length > 0 && (
                <p className="px-4 py-2.5 text-xs text-amber-700 dark:text-amber-400">
                    Couldn't load the blocklist from {unreachable.join(', ')}.
                </p>
            )}
            {entries === null ? (
                failed ? (
                    <p className="px-4 py-3.5 text-sm text-gray-500 dark:text-gray-400">
                        Couldn&apos;t load the blocklist.
                    </p>
                ) : (
                    <LoadingState />
                )
            ) : entries.length === 0 ? (
                <p className="px-4 py-3.5 text-sm text-gray-500 dark:text-gray-400">No charts blocked yet.</p>
            ) : (
                <ul className="max-h-96 divide-y divide-gray-200 overflow-y-auto dark:divide-gray-700">
                    {entries.map((entry) => {
                        const server = entry.serverID ? (serverNames.get(entry.serverID) ?? 'server') : ''
                        return (
                            <li
                                className="flex items-center gap-3 px-4 py-2.5"
                                key={`${entry.serverID ?? ''}|${entry.key}`}
                            >
                                <div className="min-w-0 flex-1">
                                    <p className="truncate text-sm font-medium text-gray-900 dark:text-gray-100">
                                        <RichText text={entry.name} />
                                        <span className="font-normal text-gray-500 dark:text-gray-400">
                                            {' · '}
                                            <RichText text={entry.artist} />
                                            {entry.charter && (
                                                <>
                                                    {' · '}
                                                    <RichText text={entry.charter} />
                                                </>
                                            )}
                                        </span>
                                    </p>
                                    <p
                                        className="truncate text-xs text-gray-500 dark:text-gray-400"
                                        title={entry.reason}
                                    >
                                        {entry.reason}
                                    </p>
                                </div>
                                {server && <Badge variant="sky">{server}</Badge>}
                                <IconButton
                                    className={iconButtonGray}
                                    icon={XMarkIcon}
                                    label={`Unblock ${songLabel(entry.artist, entry.name)}${server ? ` on ${server}` : ''}`}
                                    onClick={() => void remove(entry)}
                                />
                            </li>
                        )
                    })}
                </ul>
            )}
        </Group>
    )
}
