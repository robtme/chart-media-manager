import { FC, InputHTMLAttributes, ReactNode, useId } from 'react'

type InputProps = {
    description?: ReactNode
    error?: string
    icon?: ReactNode
    label?: string
    labelClassName?: string
    size?: 'sm' | 'md'
    trailing?: ReactNode
} & Omit<InputHTMLAttributes<HTMLInputElement>, 'size'>

export const defaultLabelClassName = 'block text-sm font-medium leading-6 text-gray-900 dark:text-gray-100'

const sizes = {
    md: 'px-3 py-1.5 text-sm h-9',
    sm: 'px-2 py-1 text-xs h-8',
}

export const Input: FC<InputProps> = ({
    className = '',
    description,
    error,
    icon,
    id,
    label,
    labelClassName = defaultLabelClassName,
    size = 'md',
    trailing,
    ...props
}) => {
    const autoID = useId()
    const fieldID = id ?? autoID

    return (
        <div className={className}>
            {label && (
                <label className={labelClassName} htmlFor={fieldID}>
                    {label}
                </label>
            )}
            {description && <p className="text-sm text-gray-500 dark:text-gray-400 mt-1">{description}</p>}
            <div className={`${label ? 'mt-1' : ''} relative flex items-center`}>
                <div className="relative grow">
                    {icon && (
                        <div className="absolute inset-y-0 left-0 pl-3 flex items-center pointer-events-none">
                            {icon}
                        </div>
                    )}
                    <input
                        className={`block w-full rounded-lg border-gray-300 dark:border-gray-600 shadow-xs focus:border-sky-500 focus:ring-1 focus:ring-sky-500 border bg-white dark:bg-gray-700 text-gray-900 dark:text-gray-100 transition-colors placeholder:text-gray-400 disabled:opacity-50 ${icon ? 'pl-10' : ''} ${trailing ? 'rounded-r-none' : ''} ${sizes[size]}`}
                        id={fieldID}
                        {...props}
                    />
                </div>
                {trailing && <div className="shrink-0">{trailing}</div>}
            </div>
            {error && <p className="mt-1 text-xs text-red-600 dark:text-red-400">{error}</p>}
        </div>
    )
}
