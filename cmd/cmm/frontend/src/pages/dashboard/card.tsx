import { FC, ReactNode } from 'react'

// CardAction is the link-styled button in a card's header.
export const CardAction: FC<{ children: ReactNode; disabled?: boolean; onClick: () => void }> = ({
    children,
    disabled,
    onClick,
}) => (
    <button
        className="flex items-center gap-1 text-sm font-medium text-sky-600 hover:text-sky-700 disabled:opacity-60 dark:text-sky-400"
        disabled={disabled}
        onClick={onClick}
        type="button"
    >
        {children}
    </button>
)

export const Card: FC<{ action?: ReactNode; children: ReactNode; className?: string; title: ReactNode }> = ({
    action,
    children,
    className = '',
    title,
}) => (
    <section className={`card p-5 ${className}`}>
        <div className="mb-4 flex items-center justify-between gap-4">
            <h2 className="text-base font-semibold text-gray-900 dark:text-gray-100">{title}</h2>
            {action}
        </div>
        {children}
    </section>
)
