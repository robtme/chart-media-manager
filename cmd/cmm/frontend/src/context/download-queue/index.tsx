import { Events } from '@wailsio/runtime'
import { FC, ReactNode, useCallback, useEffect, useMemo, useState } from 'react'

import { items } from '@utils/bindings'
import { useLatest } from '@utils/use-latest'
import { FindDownloadQueue } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { DownloadQueueContext } from './context'

// Separate from the app context so queue changes only re-render the queue's readers. Go emits
// downloadQueue on every change, so the queue reloads only then.
export const DownloadQueueProvider: FC<{ children: ReactNode }> = ({ children }) => {
    const [queue, setQueue] = useState<model.DownloadJob[]>([])
    const load = useLatest()

    const refresh = useCallback(async () => {
        await load.run(FindDownloadQueue, {
            failure: 'Failed to load the download queue',
            onResult: (res) => setQueue(items(res)),
        })
    }, [load])

    // Subscribed before loading, so a change during the first load is never missed.
    useEffect(() => {
        const off = Events.On('downloadQueue', () => void refresh())
        void refresh()
        return off
    }, [refresh])

    const value = useMemo(() => ({ queue }), [queue])

    return <DownloadQueueContext.Provider value={value}>{children}</DownloadQueueContext.Provider>
}
