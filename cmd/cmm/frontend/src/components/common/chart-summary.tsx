import { FC, ReactNode } from 'react'

import { RichText } from '@components/common/rich-text'
import { SourceLogo } from '@components/common/source-logo'
import * as model from '@wails/pkg/model/models'

// ChartSummary shows a chart's title, artist, source and charter, then meta. Its spans keep it valid inside a button.
export const ChartSummary: FC<{ chart: model.SearchResult; meta?: ReactNode }> = ({ chart, meta }) => (
    <span className="min-w-0 flex-1">
        <span className="block truncate text-sm font-medium text-gray-900 dark:text-gray-100">
            <RichText text={chart.title} />
        </span>
        <span className="block truncate text-sm text-gray-500 dark:text-gray-400">
            <RichText text={chart.artist} />
        </span>
        <span className="mt-1 flex items-center gap-1 truncate text-xs text-gray-400 dark:text-gray-500">
            <SourceLogo className="h-3.5 w-3.5 shrink-0" source={chart.listings[0].source} />
            {chart.charter && (
                <>
                    by <RichText text={chart.charter} />
                </>
            )}
            {meta}
        </span>
    </span>
)
