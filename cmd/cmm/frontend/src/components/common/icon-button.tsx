import { ComponentType, FC } from 'react'

type IconButtonProps = {
    // className sets the colours, e.g. iconButtonRed.
    className: string
    disabled?: boolean
    icon: ComponentType<{ className?: string }>
    iconClassName?: string
    // label is the accessible name and tooltip.
    label: string
    onClick: () => void
}

export const iconButtonGray =
    'text-gray-400 hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-gray-700 dark:hover:text-gray-300'
export const iconButtonRed = 'text-red-600 hover:bg-red-50 hover:text-red-900 dark:hover:bg-red-900/20'
export const iconButtonSky = 'text-sky-600 hover:bg-sky-50 hover:text-sky-900 dark:hover:bg-sky-900/20'

export const IconButton: FC<IconButtonProps> = ({
    className,
    disabled,
    icon: Icon,
    iconClassName = '',
    label,
    onClick,
}) => (
    <button
        aria-label={label}
        className={`rounded-lg p-1 transition-colors disabled:opacity-50 ${className}`}
        disabled={disabled}
        onClick={onClick}
        title={label}
        type="button"
    >
        <Icon aria-hidden="true" className={`h-4 w-4 ${iconClassName}`} />
    </button>
)
