import {
    ArrowDownTrayIcon,
    Cog8ToothIcon,
    HomeIcon,
    MagnifyingGlassIcon,
    MusicalNoteIcon,
} from '@heroicons/react/24/outline'
import { ComponentProps, FC } from 'react'

type NavItem = {
    href: string
    icon: FC<ComponentProps<'svg'>>
    name: string
    // Items with sidebar: false still resolve a page title; the queue has its own footer link.
    sidebar: boolean
}

export const navItems: NavItem[] = [
    { href: '/', icon: HomeIcon, name: 'Dashboard', sidebar: true },
    { href: '/queue', icon: ArrowDownTrayIcon, name: 'Download Queue', sidebar: false },
    { href: '/chorus', icon: MagnifyingGlassIcon, name: 'Find Charts', sidebar: true },
    { href: '/library', icon: MusicalNoteIcon, name: 'Libraries', sidebar: true },
    { href: '/settings', icon: Cog8ToothIcon, name: 'Settings', sidebar: true },
]
