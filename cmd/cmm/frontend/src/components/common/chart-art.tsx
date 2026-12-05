import { MusicalNoteIcon } from '@heroicons/react/24/outline'
import { FC, ReactNode, useState } from 'react'

import { PreviewSong } from '@context/preview/context'

import { PreviewButton } from './preview-button'

type ChartArtProps = {
    // children are overlays drawn over the art, e.g. a badge.
    children?: ReactNode
    className?: string
    // preview adds a play button for the song's preview.
    preview?: PreviewSong
    url?: string
}

// ChartArt is a chart's album art, with a placeholder when there's none or it fails to load.
export const ChartArt: FC<ChartArtProps> = ({ children, className = 'h-12 w-12', preview, url }) => {
    // Keyed by URL so a reused instance shown a different chart tries its art afresh.
    const [failedURL, setFailedURL] = useState<string>()
    const failed = !!url && failedURL === url

    return (
        <div
            // z-10 keeps the preview button above a card's stretched click target.
            className={`relative shrink-0 overflow-hidden rounded-md bg-gray-100 ring-1 ring-black/5 dark:bg-gray-700 dark:ring-white/10 ${preview ? 'z-10' : ''} ${className}`}
        >
            {url && !failed ? (
                <img
                    alt=""
                    className="h-full w-full object-cover"
                    decoding="async"
                    // Not lazy: Find Charts renders while hidden, and WebKit can leave lazy images that rendered
                    // hidden unloaded until a reload. Lists are paged, so a page holds a few dozen images at most.
                    onError={() => setFailedURL(url)}
                    src={url}
                />
            ) : (
                <div className="flex h-full w-full items-center justify-center text-gray-400 dark:text-gray-500">
                    <MusicalNoteIcon aria-hidden="true" className="h-1/2 w-1/2" />
                </div>
            )}
            {children}
            {preview && <PreviewButton song={preview} />}
        </div>
    )
}
