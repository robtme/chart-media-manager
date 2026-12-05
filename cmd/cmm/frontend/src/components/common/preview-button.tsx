import { ArrowPathIcon, PauseIcon, PlayIcon } from '@heroicons/react/24/solid'
import { FC } from 'react'

import { PreviewSong, usePreview } from '@context/preview/context'
import { songLabel } from '@utils/rich-text'

type PreviewButtonProps = {
    // className positions the overlay; it defaults to filling a relative art container.
    className?: string
    song: PreviewSong
}

// PreviewButton overlays album art with a play/stop toggle. It shows while its group/preview ancestor
// (the surrounding card or row) is hovered, and stays up while the song is the current preview.
export const PreviewButton: FC<PreviewButtonProps> = ({ className = 'absolute inset-0', song }) => {
    const { stateOf, toggle } = usePreview()
    const state = stateOf(song)
    const Icon = state === 'loading' ? ArrowPathIcon : state === 'playing' ? PauseIcon : PlayIcon

    return (
        <button
            aria-label={`${state ? 'Stop' : 'Preview'} ${songLabel(song.artist, song.title)}`}
            className={`flex items-center justify-center bg-black/40 text-white transition-opacity hover:opacity-100 focus:outline-hidden focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-sky-500 group-hover/preview:opacity-100 ${
                state ? 'opacity-100' : 'opacity-0'
            } ${className}`}
            onClick={() => toggle(song)}
            title={state ? 'Stop preview' : 'Play preview'}
            type="button"
        >
            <Icon
                aria-hidden="true"
                className={`h-1/2 max-h-7 w-1/2 max-w-7 ${state === 'loading' ? 'animate-spin' : ''}`}
            />
        </button>
    )
}
