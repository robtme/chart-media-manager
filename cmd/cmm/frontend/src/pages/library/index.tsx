import {
    ComputerDesktopIcon,
    LinkIcon,
    MusicalNoteIcon,
    PencilSquareIcon,
    PlusIcon,
    ServerStackIcon,
    TrashIcon,
} from '@heroicons/react/24/outline'
import { ComponentProps, ComponentType, FC, ReactNode, useState } from 'react'
import { Link } from 'react-router-dom'

import { Badge } from '@components/common/badge'
import { Button } from '@components/common/button'
import { EmptyState } from '@components/common/empty-state'
import { IconButton, iconButtonRed, iconButtonSky } from '@components/common/icon-button'
import CreateLibraryModal from '@components/forms/create-library'
import EditLibraryModal from '@components/forms/edit-library'
import { useAppContext } from '@context/app/context'
import { confirm } from '@utils/confirm'
import { confirmDeleteLibrary, groupLibraries, libraryVariant } from '@utils/libraries'
import { useRun } from '@utils/use-run'
import { DeleteLibrary, DeleteServer } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { AddServerModal } from './add-server'

const Row: FC<{
    actions?: ReactNode
    badge: string
    name: string
    subtitle: string
    to?: string
    variant: ComponentProps<typeof Badge>['variant']
}> = ({ actions, badge, name, subtitle, to, variant }) => {
    const body = (
        <>
            <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium text-gray-900 dark:text-gray-100">{name}</span>
                <span className="block truncate text-xs text-gray-500 dark:text-gray-400">{subtitle}</span>
            </span>
            <Badge variant={variant}>{badge}</Badge>
        </>
    )

    return (
        <li className="flex items-center gap-2 pr-3 transition-colors hover:bg-gray-50 dark:hover:bg-gray-700/40">
            {to ? (
                <Link className="flex min-w-0 flex-1 items-center gap-4 py-2.5 pl-4" to={to}>
                    {body}
                </Link>
            ) : (
                <div className="flex min-w-0 flex-1 items-center gap-4 py-2.5 pl-4">{body}</div>
            )}
            {actions}
        </li>
    )
}

const Section: FC<{
    actions?: ReactNode
    children: ReactNode
    icon: ComponentType<{ className?: string }>
    subtitle?: string
    title: string
}> = ({ actions, children, icon: Icon, subtitle, title }) => (
    <section aria-label={title} className="card overflow-hidden">
        <header className="flex items-center gap-3 border-b border-gray-200 bg-gray-50 px-4 py-2.5 dark:border-gray-700 dark:bg-gray-800/60">
            <Icon aria-hidden="true" className="h-5 w-5 shrink-0 text-gray-400 dark:text-gray-500" />
            <div className="min-w-0 flex-1">
                <h2 className="truncate text-sm font-semibold text-gray-900 dark:text-gray-100">{title}</h2>
                {subtitle && <p className="truncate text-xs text-gray-500 dark:text-gray-400">{subtitle}</p>}
            </div>
            {actions}
        </header>
        <ul className="divide-y divide-gray-100 dark:divide-gray-700/60">{children}</ul>
    </section>
)

const Library: FC = () => {
    const run = useRun()
    const { libraries, refreshLibraries, refreshServers, servers } = useAppContext()
    const groups = groupLibraries(libraries, servers)
    const [createOpen, setCreateOpen] = useState(false)
    const [addServerOpen, setAddServerOpen] = useState(false)
    // libModal targets a library on a server; a null library creates one. It outlives open so the modal
    // keeps its content while it animates closed.
    const [libModal, setLibModal] = useState({ library: null as model.Library | null, open: false, serverID: '' })

    const handleDisconnect = async (server: model.Server) => {
        if (
            !(await confirm('Disconnect Server', `Disconnect from ${server.name}? Its libraries stay on the server.`))
        ) {
            return
        }

        const ok = await run(() => DeleteServer(server.id), {
            failure: 'Failed to disconnect server',
            success: 'Server disconnected',
        })
        if (ok) void refreshServers()
    }

    const handleDeleteServerLibrary = async (library: model.Library) => {
        if (!(await confirmDeleteLibrary(library))) return

        const ok = await run(() => DeleteLibrary(library.id), {
            failure: 'Failed to delete library',
            success: 'Library deleted',
        })
        if (ok) void refreshLibraries()
    }

    return (
        <div className="space-y-6">
            <div className="flex flex-wrap justify-end gap-2">
                <Button
                    icon={<LinkIcon aria-hidden="true" className="h-4 w-4" />}
                    onClick={() => setAddServerOpen(true)}
                    variant="secondary"
                >
                    Connect server
                </Button>
                <Button icon={<PlusIcon aria-hidden="true" className="h-4 w-4" />} onClick={() => setCreateOpen(true)}>
                    Add library
                </Button>
            </div>

            <Section icon={ComputerDesktopIcon} title="On this device">
                {groups.local.map((lib) => (
                    <Row
                        badge={lib.type}
                        key={lib.id}
                        name={lib.name}
                        subtitle={lib.type === model.LibraryType.LibraryLocal ? lib.path : lib.url.split('?')[0]}
                        to={`/library/${lib.id}`}
                        variant={libraryVariant(lib)}
                    />
                ))}
                {groups.local.length === 0 && (
                    <li>
                        <EmptyState
                            description="Add a folder of songs, or a library someone shared."
                            icon={MusicalNoteIcon}
                            title="No libraries yet"
                        />
                    </li>
                )}
            </Section>

            {/* A server library with a folder here is synced; without one it's browsed live. */}
            {groups.servers.map(({ libraries: libs, server }) => (
                <Section
                    actions={
                        <>
                            <Button
                                icon={<PlusIcon aria-hidden="true" className="h-4 w-4" />}
                                onClick={() => setLibModal({ library: null, open: true, serverID: server.id })}
                                size="sm"
                                variant="secondary"
                            >
                                New library
                            </Button>
                            <IconButton
                                className={iconButtonRed}
                                icon={TrashIcon}
                                label={`Disconnect ${server.name}`}
                                onClick={() => void handleDisconnect(server)}
                            />
                        </>
                    }
                    icon={ServerStackIcon}
                    key={server.id}
                    subtitle={server.url}
                    title={server.name}
                >
                    {libs.map((lib) => (
                        <Row
                            actions={
                                <>
                                    <IconButton
                                        className={iconButtonSky}
                                        icon={PencilSquareIcon}
                                        label={`Edit ${lib.name}`}
                                        onClick={() => setLibModal({ library: lib, open: true, serverID: server.id })}
                                    />
                                    <IconButton
                                        className={iconButtonRed}
                                        icon={TrashIcon}
                                        label={`Delete ${lib.name}`}
                                        onClick={() => void handleDeleteServerLibrary(lib)}
                                    />
                                </>
                            }
                            badge={lib.path ? 'synced' : 'live'}
                            key={lib.id}
                            name={lib.name}
                            subtitle={lib.path || 'Browsed live from the server'}
                            to={`/library/${lib.id}`}
                            variant={libraryVariant(lib)}
                        />
                    ))}
                    {libs.length === 0 && (
                        <li className="px-4 py-3 text-sm text-gray-500 dark:text-gray-400">
                            No libraries on this server yet.
                        </li>
                    )}
                </Section>
            ))}

            <CreateLibraryModal onClose={() => setCreateOpen(false)} open={createOpen} />
            <AddServerModal
                onClose={() => setAddServerOpen(false)}
                onCreated={() => void refreshServers()}
                open={addServerOpen}
            />
            <EditLibraryModal
                library={libModal.library}
                onClose={() => setLibModal({ ...libModal, open: false })}
                open={libModal.open}
                serverID={libModal.serverID}
            />
        </div>
    )
}

export default Library
