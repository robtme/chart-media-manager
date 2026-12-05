import { ArrowPathIcon, ExclamationTriangleIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'

import { useAppContext } from '@context/app/context'
import { RetryOnyx } from '@wails/cmd/cmm/app'

import { Button } from './button'
import { ExternalLink } from './external-link'

// OnyxBanner reports the automatic Onyx install while a first install runs and when one fails, since Rock
// Band songs can't be converted without it.
export const OnyxBanner: FC = () => {
    const { onyxStatus: status } = useAppContext()
    if (!status) return null

    if (status.installing && !status.path) {
        return (
            <p
                className="mb-4 flex items-center gap-2 rounded-lg bg-sky-50 p-3 text-sm text-sky-800 ring-1 ring-sky-200 dark:bg-sky-900/30 dark:text-sky-300 dark:ring-sky-800"
                role="status"
            >
                <ArrowPathIcon
                    aria-hidden="true"
                    className="h-4 w-4 shrink-0 animate-spin motion-reduce:animate-none"
                />
                <span>
                    Installing <ExternalLink href="https://github.com/mtolly/onyx">Onyx</ExternalLink> by Melody Tolly,
                    which converts Rock Band songs...
                </span>
            </p>
        )
    }

    if (!status.error) return null

    return (
        <div
            className="mb-4 flex flex-col gap-3 rounded-lg bg-amber-50 p-3 text-sm text-amber-800 sm:flex-row sm:items-center dark:bg-amber-900/30 dark:text-amber-300"
            role="alert"
        >
            <ExclamationTriangleIcon aria-hidden="true" className="h-5 w-5 shrink-0" />
            <p className="flex-1">
                {status.path
                    ? `Onyx couldn't update to ${status.version}, so the installed copy is still in use.`
                    : "Onyx couldn't be installed, so Rock Band songs can't be converted."}{' '}
                <span className="text-xs opacity-80">{status.error}</span>
            </p>
            <Button
                icon={<ArrowPathIcon aria-hidden="true" className="h-4 w-4" />}
                loading={status.installing}
                onClick={() => void RetryOnyx()}
                size="sm"
                variant="secondary"
            >
                Retry
            </Button>
        </div>
    )
}
