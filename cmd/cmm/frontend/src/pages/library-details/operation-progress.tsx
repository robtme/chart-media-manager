import { XMarkIcon } from '@heroicons/react/24/outline'
import { ComponentType, FC } from 'react'

import { Button } from '@components/common/button'
import { ProgressBar } from '@components/common/progress-bar'
import { ProgressEvent } from '@wails/cmd/cmm/models'

type OperationProgressProps = {
    // fallback describes the work before the first progress event arrives.
    fallback: string
    icon: ComponentType<{ className?: string }>
    iconClassName: string
    onStop?: () => void
    progress?: ProgressEvent
    title: string
    verb: string
}

export const OperationProgress: FC<OperationProgressProps> = ({
    fallback,
    icon: Icon,
    iconClassName,
    onStop,
    progress,
    title,
    verb,
}) => (
    <div className="card relative mb-6 p-12 text-center" role="status">
        {onStop && (
            <div className="absolute right-4 top-4">
                <Button
                    icon={<XMarkIcon aria-hidden="true" className="h-3 w-3" />}
                    onClick={onStop}
                    size="xs"
                    variant="danger"
                >
                    Stop
                </Button>
            </div>
        )}
        <Icon aria-hidden="true" className={`mx-auto h-12 w-12 text-sky-500 ${iconClassName}`} />
        <h3 className="mt-2 text-sm font-semibold text-gray-900 dark:text-gray-100">{title}</h3>
        {progress ? (
            <div className="mx-auto mt-4 max-w-xs">
                <ProgressBar
                    current={progress.current}
                    label={progress.song ? `${verb} ${progress.song}...` : 'Processing...'}
                    total={progress.total}
                />
            </div>
        ) : (
            <p className="mt-1 text-sm text-gray-500 dark:text-gray-400">{fallback}</p>
        )}
    </div>
)
