import { createContext, useContext } from 'react'

import * as model from '@wails/pkg/model/models'

type DownloadQueueState = {
    queue: model.DownloadJob[]
}

export const DownloadQueueContext = createContext<DownloadQueueState | undefined>(undefined)

export const useDownloadQueue = () => {
    const context = useContext(DownloadQueueContext)
    if (context === undefined) {
        throw new Error('useDownloadQueue must be used within a DownloadQueueProvider')
    }
    return context
}
