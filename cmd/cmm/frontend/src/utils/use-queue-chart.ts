import { useCallback } from 'react'

import { DownloadSongs } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { songLabel } from './rich-text'
import { useRun } from './use-run'

// useQueueChart queues a chart for download into a library, toasting the result. It resolves to whether the
// chart was queued.
export const useQueueChart = () => {
    const run = useRun()

    return useCallback(
        (libraryID: string, chart: model.SearchResult, setBusy?: (busy: boolean) => void) =>
            run(() => DownloadSongs(libraryID, [chart]), {
                failure: 'Download failed',
                setBusy,
                success: `${songLabel(chart.artist, chart.title)} added to queue`,
            }),
        [run]
    )
}
