import { ArrowPathIcon } from '@heroicons/react/24/outline'
import { FC, useEffect, useState } from 'react'

import { IconButton, iconButtonGray } from '@components/common/icon-button'
import { useLatest } from '@utils/use-latest'
import { useRun } from '@utils/use-run'
import { CheckForUpdates, GetVersion, UpdateAvailable } from '@wails/cmd/cmm/app'

// VersionCheck shows the running version beside an icon button that opens the update window.
export const VersionCheck: FC = () => {
    const [spinning, setSpinning] = useState(false)
    const [version, setVersion] = useState('')
    const run = useRun()
    const versionCall = useLatest()

    useEffect(() => {
        void versionCall.run(GetVersion, { failure: 'Failed to load version', onResult: setVersion })
    }, [versionCall])

    // CheckForUpdates returns as soon as the update window opens, so the check runs first to time the spin.
    const handleCheck = () =>
        run(
            async () => {
                await UpdateAvailable()
                await CheckForUpdates()
            },
            { failure: "Couldn't check for updates", setBusy: setSpinning }
        )

    return (
        <div className="flex items-center gap-2">
            {version && <span className="text-xs text-gray-500 dark:text-gray-400">{version}</span>}
            {/* The update window reports the result, including "up to date". */}
            <IconButton
                className={iconButtonGray}
                icon={ArrowPathIcon}
                iconClassName={spinning ? 'animate-spin motion-reduce:animate-none' : ''}
                label="Check for updates"
                onClick={() => void handleCheck()}
            />
        </div>
    )
}
