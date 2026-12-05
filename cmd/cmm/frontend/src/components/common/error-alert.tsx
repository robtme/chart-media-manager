import { FC } from 'react'

export const ErrorAlert: FC<{ message: string }> = ({ message }) =>
    message ? (
        <p
            className="rounded-lg bg-red-50 p-2 text-xs font-medium text-red-800 dark:bg-red-900/30 dark:text-red-400"
            role="alert"
        >
            {message}
        </p>
    ) : null
