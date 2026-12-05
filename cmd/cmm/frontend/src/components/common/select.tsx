import { FC, SelectHTMLAttributes, useId } from 'react'

import { defaultLabelClassName } from './input'

type SelectProps = {
    label?: string
    labelClassName?: string
    size?: 'sm' | 'md'
} & Omit<SelectHTMLAttributes<HTMLSelectElement>, 'size'>

const sizes = {
    md: 'px-3 py-1.5 text-sm h-9',
    sm: 'px-2 py-1 text-xs h-8',
}

export const Select: FC<SelectProps> = ({
    children,
    className = '',
    id,
    label,
    labelClassName = defaultLabelClassName,
    size = 'md',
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
            <select
                className={`${label ? 'mt-1' : ''} block w-full rounded-lg border-gray-300 dark:border-gray-600 shadow-xs focus:border-sky-500 focus:ring-sky-500 border bg-white dark:bg-gray-700 text-gray-900 dark:text-gray-100 transition-colors disabled:opacity-50 ${sizes[size]}`}
                id={fieldID}
                {...props}
            >
                {children}
            </select>
        </div>
    )
}
