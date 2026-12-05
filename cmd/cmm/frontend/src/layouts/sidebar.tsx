import { ArrowDownTrayIcon, ArrowUpCircleIcon, ChevronDoubleLeftIcon, PlusIcon } from '@heroicons/react/24/outline'
import { FC, ReactNode, useEffect, useState } from 'react'
import { Link, useLocation } from 'react-router-dom'

import symbolColored from '@assets/images/symbol.svg'
import { BadgeVariant } from '@components/common/badge'
import { useAppContext } from '@context/app/context'
import { useDownloadQueue } from '@context/download-queue/context'
import { groupLibraries, libraryLabel, libraryVariant } from '@utils/libraries'
import { plural } from '@utils/plural'
import { CheckForUpdates, UpdateAvailable } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { navItems } from './nav-items'

type SidebarItemProps = {
    active?: boolean
    ariaExpanded?: boolean
    ariaLabel?: string
    collapsed?: boolean
    icon: ReactNode
    label: string
    onClick?: () => void
    // title is the tooltip; collapsed items fall back to their label, since it's hidden.
    title?: string
    to?: string
    trailing?: ReactNode
}

// libraryBadges style each library variant in the sidebar's own way; libraryVariant picks the variant.
const libraryBadges: Record<BadgeVariant, string> = {
    amber: 'bg-amber-100 text-amber-700 dark:bg-amber-500/15 dark:text-amber-300',
    gray: 'bg-gray-100 text-gray-700 dark:bg-gray-500/15 dark:text-gray-300',
    green: 'bg-green-100 text-green-700 dark:bg-green-500/15 dark:text-green-300',
    purple: 'bg-purple-100 text-purple-700 dark:bg-purple-500/15 dark:text-purple-300',
    red: 'bg-red-100 text-red-700 dark:bg-red-500/15 dark:text-red-300',
    sky: 'bg-sky-100 text-sky-700 dark:bg-sky-500/15 dark:text-sky-300',
}

// The rail animates only its width and the labels only their opacity. Icons sit at the same x in both
// states, so nothing jumps; the collapsed rail is exactly wide enough to centre them.
export const widthTransition = 'duration-200 ease-out motion-reduce:transition-none'

const iconClass = (active?: boolean) =>
    `h-5 w-5 shrink-0 transition-colors ${
        active
            ? 'text-sky-600 dark:text-sky-400'
            : 'text-gray-400 group-hover:text-gray-600 dark:text-gray-500 dark:group-hover:text-gray-300'
    }`

const fadeClass = (collapsed?: boolean) =>
    `whitespace-nowrap transition-opacity ${widthTransition} ${collapsed ? 'opacity-0' : 'opacity-100'}`

const SidebarItem: FC<SidebarItemProps> = ({
    active,
    ariaExpanded,
    ariaLabel,
    collapsed,
    icon,
    label,
    onClick,
    title,
    to,
    trailing,
}) => {
    const className = `group flex w-full items-center gap-x-3 rounded-lg px-2.5 py-2 text-sm font-medium transition-colors focus-visible:outline-hidden focus-visible:ring-2 focus-visible:ring-sky-500 ${
        active
            ? 'bg-sky-50 text-sky-700 dark:bg-sky-500/10 dark:text-sky-300'
            : 'text-gray-600 hover:bg-gray-100 hover:text-gray-900 dark:text-gray-400 dark:hover:bg-white/5 dark:hover:text-white'
    }`
    const content = (
        <>
            {icon}
            <span className={`min-w-0 flex-1 truncate text-left ${fadeClass(collapsed)}`}>{label}</span>
            {trailing}
        </>
    )
    const tooltip = collapsed ? (title ?? label) : title

    return to ? (
        <Link aria-current={active ? 'page' : undefined} className={className} title={tooltip} to={to}>
            {content}
        </Link>
    ) : (
        <button
            aria-expanded={ariaExpanded}
            aria-label={ariaLabel}
            className={className}
            onClick={onClick}
            title={tooltip}
            type="button"
        >
            {content}
        </button>
    )
}

const DownloadQueueItem: FC<{ collapsed?: boolean }> = ({ collapsed }) => {
    const { queue } = useDownloadQueue()
    const { pathname } = useLocation()

    const activeCount = queue.filter((job) => job.active).length

    return (
        <SidebarItem
            active={pathname === '/queue'}
            collapsed={collapsed}
            icon={
                <span className="relative flex shrink-0">
                    <ArrowDownTrayIcon aria-hidden="true" className={iconClass(pathname === '/queue')} />
                    {activeCount > 0 && (
                        <span className="absolute -right-0.5 -top-0.5 h-2 w-2 rounded-full bg-sky-500 ring-2 ring-white dark:ring-gray-950" />
                    )}
                </span>
            }
            label="Downloads"
            title={`${plural(activeCount, 'download')} in progress`}
            to="/queue"
            trailing={
                activeCount > 0 && (
                    <span
                        className={`rounded-full bg-sky-600 px-1.5 text-[0.625rem] font-semibold leading-4 text-white ${fadeClass(collapsed)}`}
                    >
                        {activeCount}
                    </span>
                )
            }
        />
    )
}

// One check per launch, shared by the mobile and desktop sidebars. Offline or rate-limited checks
// fail quietly; the About tab's button reports errors.
let updateCheck: Promise<string> | undefined

const UpdateItem: FC<{ collapsed?: boolean }> = ({ collapsed }) => {
    const [version, setVersion] = useState('')

    useEffect(() => {
        updateCheck ??= UpdateAvailable().catch(() => '')
        void updateCheck.then(setVersion)
    }, [])

    if (!version) return null

    return (
        // Styled like the downloads item: a dot on the icon, the version in its pill.
        <SidebarItem
            collapsed={collapsed}
            icon={
                <span className="relative flex shrink-0">
                    <ArrowUpCircleIcon aria-hidden="true" className={iconClass()} />
                    <span className="absolute -right-0.5 -top-0.5 h-2 w-2 rounded-full bg-sky-500 ring-2 ring-white dark:ring-gray-950" />
                </span>
            }
            label="Update available"
            onClick={() => void CheckForUpdates()}
            title={`Version ${version} is available`}
            trailing={
                <span
                    className={`rounded-full bg-sky-600 px-1.5 text-[0.625rem] font-semibold leading-4 text-white ${fadeClass(collapsed)}`}
                >
                    v{version}
                </span>
            }
        />
    )
}

// Sidebar renders the mobile drawer's contents, or the desktop rail when onToggleCollapsed is set.
export const Sidebar: FC<{ collapsed?: boolean; onCreate: () => void; onToggleCollapsed?: () => void }> = ({
    collapsed,
    onCreate,
    onToggleCollapsed,
}) => {
    const { libraries, librariesLoaded, servers } = useAppContext()
    const needsLibrary = librariesLoaded && libraries.length === 0
    const { pathname } = useLocation()

    const groups = groupLibraries(libraries, servers)
    const sidebarLibraries = [...groups.local, ...groups.servers.flatMap((g) => g.libraries)]

    return (
        <div
            className={`flex grow flex-col overflow-hidden bg-white dark:bg-gray-950 ${
                onToggleCollapsed ? 'border-r border-gray-200 dark:border-white/10' : ''
            }`}
        >
            {/* The logo is centred on the icon column below it, so it stays put as the rail resizes. */}
            <div className="flex h-16 shrink-0 items-center gap-x-3 pl-4.5">
                <img alt="" className="h-7 w-7 shrink-0" src={symbolColored} />
                <span className={`text-sm font-semibold text-gray-900 dark:text-white ${fadeClass(collapsed)}`}>
                    Chart Media Manager
                </span>
            </div>

            <nav className="flex flex-1 flex-col gap-y-6 overflow-y-auto overflow-x-hidden px-3 pb-4">
                <ul className="space-y-0.5">
                    {navItems
                        .filter((item) => item.sidebar)
                        .map((item) => {
                            const active = pathname === item.href
                            return (
                                <li key={item.name}>
                                    <SidebarItem
                                        active={active}
                                        collapsed={collapsed}
                                        icon={<item.icon aria-hidden="true" className={iconClass(active)} />}
                                        label={item.name}
                                        to={item.href}
                                    />
                                </li>
                            )
                        })}
                </ul>

                <div>
                    {/* Collapsed, the heading gives way to a divider in the same space, so the list doesn't shift. */}
                    <div className="relative mb-1 flex h-6 items-center px-2.5">
                        <span
                            className={`text-[0.6875rem] font-semibold uppercase tracking-wider text-gray-400 dark:text-gray-500 ${fadeClass(collapsed)}`}
                        >
                            Your Libraries
                        </span>
                        <span
                            className={`absolute inset-x-2.5 h-px bg-gray-200 transition-opacity dark:bg-white/10 ${widthTransition} ${
                                collapsed ? 'opacity-100' : 'opacity-0'
                            }`}
                        />
                    </div>
                    <ul className="space-y-0.5">
                        {sidebarLibraries.map((lib) => (
                            <li key={lib.id}>
                                <SidebarItem
                                    active={pathname === `/library/${lib.id}`}
                                    collapsed={collapsed}
                                    icon={
                                        <span
                                            className={`flex h-5 w-5 shrink-0 items-center justify-center rounded-md text-[0.625rem] font-semibold ${libraryBadges[libraryVariant(lib)]}`}
                                        >
                                            {lib.name.charAt(0).toUpperCase()}
                                        </span>
                                    }
                                    label={lib.name}
                                    title={
                                        lib.type === model.LibraryType.LibraryServer
                                            ? libraryLabel(lib, servers)
                                            : undefined
                                    }
                                    to={`/library/${lib.id}`}
                                />
                            </li>
                        ))}
                        <li>
                            <SidebarItem
                                collapsed={collapsed}
                                icon={
                                    <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-md border border-dashed border-gray-300 text-gray-400 transition-colors group-hover:border-gray-400 group-hover:text-gray-600 dark:border-gray-600 dark:text-gray-500 dark:group-hover:text-gray-300">
                                        <PlusIcon aria-hidden="true" className="h-3 w-3" />
                                    </span>
                                }
                                label="Add library"
                                onClick={onCreate}
                                trailing={
                                    needsLibrary && (
                                        <span
                                            className={`rounded-full bg-sky-600 px-1.5 text-[0.625rem] font-semibold leading-4 text-white ${fadeClass(collapsed)}`}
                                        >
                                            Start here
                                        </span>
                                    )
                                }
                            />
                        </li>
                    </ul>
                </div>
            </nav>

            <div className="space-y-0.5 border-t border-gray-200 px-3 py-3 dark:border-white/10">
                <UpdateItem collapsed={collapsed} />
                <DownloadQueueItem collapsed={collapsed} />
                {onToggleCollapsed && (
                    <SidebarItem
                        ariaExpanded={!collapsed}
                        ariaLabel={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
                        collapsed={collapsed}
                        icon={
                            <ChevronDoubleLeftIcon
                                aria-hidden="true"
                                className={`${iconClass()} transition-transform ${widthTransition} ${collapsed ? 'rotate-180' : ''}`}
                            />
                        }
                        label="Collapse"
                        onClick={onToggleCollapsed}
                        title={collapsed ? 'Expand sidebar' : undefined}
                    />
                )}
            </div>
        </div>
    )
}
