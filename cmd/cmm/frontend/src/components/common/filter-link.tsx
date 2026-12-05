import { FC, ReactNode } from 'react'

// FilterLink is a clickable name (an artist, album or charter) that narrows a list to it. It's an inline span
// rather than a button, so the line it sits in still truncates with an ellipsis.
export const FilterLink: FC<{ children: ReactNode; className?: string; label: string; onClick: () => void }> = ({
    children,
    className = '',
    label,
    onClick,
}) => (
    <span
        aria-label={label}
        className={`-mx-1 cursor-pointer rounded-sm px-1 transition-colors duration-150 hover:bg-sky-100 hover:text-sky-700 focus:outline-hidden focus-visible:ring-2 focus-visible:ring-sky-500 dark:hover:bg-sky-900/40 dark:hover:text-sky-300 ${className}`}
        onClick={onClick}
        onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault()
                onClick()
            }
        }}
        role="button"
        tabIndex={0}
        title={label}
    >
        {children}
    </span>
)
