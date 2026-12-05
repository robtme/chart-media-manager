import { ArrowPathIcon } from '@heroicons/react/24/outline'
import { ButtonHTMLAttributes, FC, ReactNode } from 'react'

type ButtonProps = {
    icon?: ReactNode
    loading?: boolean
    size?: 'md' | 'sm' | 'xs'
    variant?: 'danger' | 'primary' | 'secondary' | 'success'
} & ButtonHTMLAttributes<HTMLButtonElement>

const baseClasses =
    'inline-flex items-center justify-center font-medium transition-colors focus:outline-hidden disabled:opacity-50 disabled:cursor-not-allowed rounded-lg border'

const variants = {
    danger: 'bg-red-600 text-white hover:bg-red-700 active:bg-red-800 border-red-700/50 focus-visible:ring-2 focus-visible:ring-red-500 shadow-xs',
    primary:
        'bg-sky-600 text-white hover:bg-sky-700 active:bg-sky-800 border-sky-700/50 focus-visible:ring-2 focus-visible:ring-sky-500 shadow-xs',
    secondary:
        'bg-white dark:bg-gray-700/50 border-gray-300 dark:border-gray-600 text-gray-700 dark:text-gray-300 hover:bg-gray-50 dark:hover:bg-gray-600 active:bg-gray-100 dark:active:bg-gray-600/80 focus-visible:ring-2 focus-visible:ring-sky-500 shadow-xs',
    success:
        'bg-emerald-600 text-white hover:bg-emerald-700 active:bg-emerald-800 border-emerald-700/50 focus-visible:ring-2 focus-visible:ring-emerald-500 shadow-xs',
}

const sizes = {
    md: 'px-3.5 py-1.5 text-sm h-9',
    sm: 'px-3 py-1 text-xs h-8',
    xs: 'px-2 py-1 text-[10px] h-7',
}

export const Button: FC<ButtonProps> = ({
    children,
    className = '',
    disabled,
    icon,
    loading = false,
    size = 'md',
    type = 'button',
    variant = 'primary',
    ...props
}) => (
    <button
        className={`${baseClasses} ${variants[variant]} ${sizes[size]} ${className}`}
        disabled={disabled || loading}
        type={type}
        {...props}
    >
        {loading && <ArrowPathIcon aria-hidden="true" className="-ml-1 mr-2 h-4 w-4 animate-spin text-current" />}
        {!loading && icon && <span className={children ? 'mr-1.5' : ''}>{icon}</span>}
        {children}
    </button>
)
