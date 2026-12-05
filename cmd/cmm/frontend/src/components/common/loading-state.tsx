import { ArrowPathIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'

type LoadingStateProps = {
    message?: string
    submessage?: string
}

export const LoadingState: FC<LoadingStateProps> = ({ message = 'Loading...', submessage }) => (
    <div className="py-12 text-center" role="status">
        <ArrowPathIcon aria-hidden="true" className="mx-auto h-12 w-12 animate-spin text-sky-500" />
        <h3 className="mt-2 text-sm font-semibold text-gray-900 dark:text-gray-100">{message}</h3>
        {submessage && <p className="mt-1 text-sm text-gray-500 dark:text-gray-400">{submessage}</p>}
    </div>
)
