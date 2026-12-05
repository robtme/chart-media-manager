import { FC } from 'react'

type ProgressBarProps = {
    current: number
    label?: string
    total: number
}

export const ProgressBar: FC<ProgressBarProps> = ({ current, label, total }) => {
    const percentage = total > 0 ? Math.round((current / total) * 100) : 0

    return (
        <div className="w-full">
            <div className="mb-1 flex items-center justify-between text-xs text-gray-500 dark:text-gray-400">
                <span className="truncate">{label}</span>
                <span className="ml-2 shrink-0">
                    {total > 0 && `${current} / ${total} · `}
                    {percentage}%
                </span>
            </div>
            <div
                aria-label={label}
                aria-valuemax={100}
                aria-valuemin={0}
                aria-valuenow={percentage}
                className="h-1.5 w-full rounded-full bg-gray-200 dark:bg-gray-700"
                role="progressbar"
            >
                <div
                    className="h-1.5 rounded-full bg-sky-600 transition-all duration-300"
                    style={{ width: `${percentage}%` }}
                />
            </div>
        </div>
    )
}
