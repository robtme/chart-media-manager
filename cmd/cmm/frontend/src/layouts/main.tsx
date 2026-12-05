import { Dialog, DialogBackdrop, DialogPanel, TransitionChild } from '@headlessui/react'
import { Bars3Icon, XMarkIcon } from '@heroicons/react/24/outline'
import { FC, ReactNode, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { useLocation } from 'react-router-dom'

import { OnyxBanner } from '@components/common/onyx-banner'
import { ToastBanner } from '@components/common/toast-banner'
import { VersionCheck } from '@components/common/version-check'
import { WelcomeCard } from '@components/common/welcome-card'
import CreateLibraryModal from '@components/forms/create-library'
import { load, save } from '@utils/storage'

import { navItems } from './nav-items'
import { Sidebar, widthTransition } from './sidebar'

const PageTitle: FC = () => {
    const { pathname } = useLocation()

    let title = navItems.find((item) => item.href === pathname)?.name ?? 'Dashboard'
    if (pathname.startsWith('/library/')) {
        title = 'Library Details'
    }

    return (
        <div className="mb-4 flex items-center justify-between gap-4">
            <h1 className="-ml-0.5 pl-0 text-xl font-semibold text-gray-900 dark:text-gray-100">{title}</h1>
            {pathname === '/' && <VersionCheck />}
        </div>
    )
}

const MainLayout: FC<{ children: ReactNode }> = ({ children }) => {
    const [sidebarOpen, setSidebarOpen] = useState(false)
    const [sidebarCollapsed, setSidebarCollapsed] = useState(() => load('sidebarCollapsed') === 'true')
    const [createModalOpen, setCreateModalOpen] = useState(false)
    const { pathname } = useLocation()
    const pageRef = useRef<HTMLDivElement>(null)

    // Restarting the CSS animation rather than keying the page on pathname means moving between two
    // libraries doesn't remount the page and drop its state. It's a layout effect so the restart lands
    // before the new page is painted; after, the page would show for a frame, then vanish and fade in.
    useLayoutEffect(() => {
        const page = pageRef.current
        if (!page) return
        // getAnimations() omits finished animations, so restart it by clearing it across a reflow.
        page.style.animation = 'none'
        void page.offsetWidth
        page.style.animation = ''
    }, [pathname])

    // The small-screen drawer covers the page, so navigating from it closes it.
    useEffect(() => setSidebarOpen(false), [pathname])

    useEffect(() => {
        save('sidebarCollapsed', sidebarCollapsed.toString())
    }, [sidebarCollapsed])

    return (
        <div className="flex min-h-screen flex-col bg-gray-50 dark:bg-gray-900">
            {/* Sidebar for small screens. */}
            <Dialog className="relative z-50 lg:hidden" onClose={setSidebarOpen} open={sidebarOpen}>
                <DialogBackdrop
                    className="fixed inset-0 bg-gray-900/80 transition-opacity duration-300 ease-linear data-closed:opacity-0"
                    transition
                />
                <div className="fixed inset-0 flex">
                    <DialogPanel
                        className="relative mr-16 flex w-full max-w-xxs flex-1 transform transition duration-300 ease-in-out data-closed:-translate-x-full"
                        transition
                    >
                        <TransitionChild>
                            <div className="absolute left-full top-0 flex w-16 justify-center pt-5 duration-300 ease-in-out data-closed:opacity-0">
                                <button className="-m-2.5 p-2.5" onClick={() => setSidebarOpen(false)} type="button">
                                    <span className="sr-only">Close sidebar</span>
                                    <XMarkIcon aria-hidden="true" className="h-6 w-6 text-white" />
                                </button>
                            </div>
                        </TransitionChild>
                        <Sidebar
                            onCreate={() => {
                                setSidebarOpen(false)
                                setCreateModalOpen(true)
                            }}
                        />
                    </DialogPanel>
                </div>
            </Dialog>

            {/* Header for small screens. */}
            <div className="sticky top-0 z-40 flex items-center gap-x-6 border-b border-gray-200 bg-white px-4 py-4 dark:border-white/10 dark:bg-gray-950 sm:px-6 lg:hidden">
                <button
                    className="-m-2.5 p-2.5 text-gray-500 hover:text-gray-900 dark:text-gray-400 dark:hover:text-white lg:hidden"
                    onClick={() => setSidebarOpen(true)}
                    type="button"
                >
                    <span className="sr-only">Open sidebar</span>
                    <Bars3Icon aria-hidden="true" className="h-6 w-6" />
                </button>
                <div className="flex-1 text-sm font-semibold leading-6 text-gray-900 dark:text-white">
                    Chart Media Manager
                </div>
            </div>

            {/* Sidebar for large screens. */}
            <div
                className={`hidden transition-[width] lg:fixed lg:inset-y-0 lg:z-50 lg:flex lg:flex-col ${widthTransition} ${
                    sidebarCollapsed ? 'lg:w-16' : 'lg:w-56'
                }`}
            >
                <Sidebar
                    collapsed={sidebarCollapsed}
                    onCreate={() => setCreateModalOpen(true)}
                    onToggleCollapsed={() => setSidebarCollapsed(!sidebarCollapsed)}
                />
            </div>

            <main
                className={`flex-1 px-4 py-10 transition-[padding] sm:px-6 lg:pr-8 ${widthTransition} ${
                    sidebarCollapsed ? 'lg:pl-20' : 'lg:pl-60'
                }`}
            >
                <div className="flex h-full flex-col px-4 sm:px-6 lg:px-8">
                    {/* Capped and centred so pages don't stretch edge to edge on large displays. */}
                    <div className="animate-fade-in-up mx-auto flex w-full max-w-7xl flex-1 flex-col" ref={pageRef}>
                        <OnyxBanner />
                        {(pathname === '/' || pathname === '/chorus') && (
                            <WelcomeCard onCreate={() => setCreateModalOpen(true)} />
                        )}
                        <PageTitle />
                        <div className="flex-1">{children}</div>
                    </div>
                    <ToastBanner />
                </div>
            </main>
            <CreateLibraryModal onClose={() => setCreateModalOpen(false)} open={createModalOpen} />
        </div>
    )
}

export default MainLayout
