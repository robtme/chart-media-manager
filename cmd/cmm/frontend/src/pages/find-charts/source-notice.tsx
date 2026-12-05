import { ArrowPathIcon, ExclamationTriangleIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'

import { Button } from '@components/common/button'

// SourceNotice explains results missing a source that failed, rather than letting them pass as complete.
export const SourceNotice: FC<{ onRetry: () => void; retrying: boolean; sources: string[]; unavailable: string[] }> = ({
    onRetry,
    retrying,
    sources,
    unavailable,
}) => {
    const answered = sources.filter((source) => !unavailable.includes(source))

    return (
        <div
            className="flex flex-col gap-3 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-800 dark:border-amber-800 dark:bg-amber-900/30 dark:text-amber-300 sm:flex-row sm:items-center"
            role="status"
        >
            <ExclamationTriangleIcon aria-hidden="true" className="h-5 w-5 shrink-0" />
            <p className="flex-1">
                {unavailable.join(' and ')} didn&apos;t respond
                {answered.length > 0
                    ? `, so these results are only from ${answered.join(' and ')}.`
                    : '. Try again in a moment.'}
            </p>
            <Button
                icon={<ArrowPathIcon aria-hidden="true" className="h-4 w-4" />}
                loading={retrying}
                onClick={onRetry}
                size="sm"
                variant="secondary"
            >
                Try again
            </Button>
        </div>
    )
}
