import { FC, ReactNode } from 'react'

export type BadgeVariant = 'amber' | 'gray' | 'green' | 'purple' | 'red' | 'sky'

type BadgeProps = {
    children: ReactNode
    variant?: BadgeVariant
}

const variants: Record<BadgeVariant, string> = {
    amber: 'bg-amber-100 dark:bg-amber-900/30 text-amber-700 dark:text-amber-300 border-amber-200 dark:border-amber-800',
    gray: 'bg-gray-100 dark:bg-gray-700/50 text-gray-700 dark:text-gray-300 border-gray-200 dark:border-gray-600',
    green: 'bg-green-100 dark:bg-green-900/30 text-green-700 dark:text-green-300 border-green-200 dark:border-green-800',
    purple: 'bg-purple-100 dark:bg-purple-900/30 text-purple-700 dark:text-purple-300 border-purple-200 dark:border-purple-800',
    red: 'bg-red-100 dark:bg-red-900/30 text-red-700 dark:text-red-300 border-red-200 dark:border-red-800',
    sky: 'bg-sky-100 dark:bg-sky-900/30 text-sky-700 dark:text-sky-300 border-sky-200 dark:border-sky-800',
}

export const Badge: FC<BadgeProps> = ({ children, variant = 'gray' }) => (
    <span
        className={`inline-flex items-center whitespace-nowrap rounded-full border px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider transition-colors ${variants[variant]}`}
    >
        {children}
    </span>
)
