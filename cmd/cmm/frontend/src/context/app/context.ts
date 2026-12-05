import { createContext, useContext } from 'react'

import { ProgressEvent } from '@wails/cmd/cmm/models'
import * as model from '@wails/pkg/model/models'

type AppState = {
    // difficultyProgress tracks library-wide difficulty generation or removal.
    difficultyProgress: Record<string, ProgressEvent>
    // iconNames maps song.ini icon codes to their game, empty until loaded.
    iconNames: Record<string, string>
    libraries: model.Library[]
    // librariesLoaded tells "no libraries yet" apart from "still loading them".
    librariesLoaded: boolean
    // onyxStatus is the automatic Onyx install's state, null until first loaded.
    onyxStatus: model.OnyxStatus | null
    refreshLibraries: () => Promise<void>
    refreshServers: () => Promise<void>
    refreshSettings: () => Promise<void>
    restoreProgress: Record<string, ProgressEvent>
    servers: model.Server[]
    // serversLoaded tells "still loading server libraries" apart from "this library doesn't exist".
    serversLoaded: boolean
    setDifficultyProgress: (libraryID: string, progress: ProgressEvent | null) => void
    setRestoreProgress: (libraryID: string, progress: ProgressEvent | null) => void
    setSyncProgress: (libraryID: string, progress: ProgressEvent | null) => void
    // settings is the saved settings, null until first loaded.
    settings: model.Settings | null
    syncProgress: Record<string, ProgressEvent>
}

export const AppContext = createContext<AppState | undefined>(undefined)

export const useAppContext = () => {
    const context = useContext(AppContext)
    if (context === undefined) {
        throw new Error('useAppContext must be used within an AppProvider')
    }
    return context
}
