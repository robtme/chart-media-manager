import { FC, useState } from 'react'

import { ChartArt } from '@components/common/chart-art'
import { ChartSummary } from '@components/common/chart-summary'
import { LibrarySelect } from '@components/common/library-select'
import { Modal } from '@components/common/modal'
import { ModalFooter } from '@components/common/modal-footer'
import { openExternal } from '@utils/open-external'
import { useDownloadTarget } from '@utils/use-library-choice'
import { useQueueChart } from '@utils/use-queue-chart'
import * as model from '@wails/pkg/model/models'

// DownloadDialog confirms where a chart goes, then queues it. Charts the source won't serve directly
// open their download page instead. chart outlives open so the content stays put while it fades out.
export const DownloadDialog: FC<{ chart: model.SearchResult | null; onClose: () => void; open: boolean }> = ({
    chart,
    onClose,
    open,
}) => {
    const queueChart = useQueueChart()
    const target = useDownloadTarget()
    const [queueing, setQueueing] = useState(false)

    const handleConfirm = async () => {
        if (!chart) return

        if (!chart.directDownload) {
            void openExternal(chart.listings[0].downloadURL)
            onClose()
            return
        }

        if (await queueChart(target.value, chart, setQueueing)) onClose()
    }

    return (
        <Modal
            footer={
                <ModalFooter
                    confirmDisabled={chart?.directDownload !== false && !target.value}
                    confirmLabel={chart?.directDownload === false ? 'Open download page' : 'Add to queue'}
                    loading={queueing}
                    loadingLabel="Adding..."
                    onCancel={onClose}
                    onConfirm={() => void handleConfirm()}
                />
            }
            onClose={onClose}
            open={open}
            size="md"
            title="Download chart"
        >
            {chart && (
                <div className="space-y-4">
                    <div className="flex items-center gap-3">
                        <ChartArt className="h-16 w-16" preview={chart} url={chart.albumArtURL} />
                        <ChartSummary chart={chart} />
                    </div>

                    {chart.directDownload ? (
                        <LibrarySelect choice={target} emptyLabel="Add a library first" label="Download to" />
                    ) : (
                        <p className="text-sm text-gray-500 dark:text-gray-400">
                            {chart.listings[0].source} doesn&apos;t allow direct downloads for this chart, so it opens
                            in your browser.
                        </p>
                    )}
                </div>
            )}
        </Modal>
    )
}
