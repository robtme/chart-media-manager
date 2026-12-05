import { createContext, useContext } from 'react'

export type PreviewState = 'loading' | 'playing'

// PreviewSong is anything with an artist and title to look up; songs are keyed by both, so the same
// song shows as playing wherever it appears. album, when known, picks the original over remix albums.
export type PreviewSong = {
    album?: string
    artist: string
    title: string
}

type PreviewControls = {
    stop: () => void
    toggle: (song: PreviewSong) => void
}

type PreviewContextState = {
    // stateOf returns the song's preview state, or undefined when it isn't the current preview.
    stateOf: (song: PreviewSong) => PreviewState | undefined
} & PreviewControls

// The controls are stable and kept apart from the state, so a page that only stops previews doesn't
// re-render each time one starts or stops.
export const PreviewControlsContext = createContext<PreviewControls | undefined>(undefined)
export const PreviewStateContext = createContext<Pick<PreviewContextState, 'stateOf'> | undefined>(undefined)

// usePreviewControls gives the stable stop and toggle without subscribing to which song is playing.
export const usePreviewControls = () => {
    const context = useContext(PreviewControlsContext)
    if (context === undefined) {
        throw new Error('usePreviewControls must be used within a PreviewProvider')
    }
    return context
}

export const usePreview = (): PreviewContextState => {
    const state = useContext(PreviewStateContext)
    if (state === undefined) {
        throw new Error('usePreview must be used within a PreviewProvider')
    }
    return { ...usePreviewControls(), ...state }
}
