import { useCallback, useMemo, useSyncExternalStore } from 'react'

import { useAppContext } from '@context/app/context'
import * as model from '@wails/pkg/model/models'

import { libraryLabel } from './libraries'
import { load, save } from './storage'

// Choices are remembered per key and shared by every caller using that key, so a library picked on one
// page is the one the others show, even Find Charts, which stays mounted in the background.
const listeners = new Set<() => void>()

const subscribe = (listener: () => void) => {
    listeners.add(listener)
    return () => {
        listeners.delete(listener)
    }
}

export type LibraryChoice = ReturnType<typeof useLibraryChoice>

// useLibraryChoice lists the libraries filter allows and tracks the chosen one's ID, remembered under
// storageKey. The last choice wins while it's still offered; otherwise the first library is chosen.
export const useLibraryChoice = (storageKey: string, filter: (library: model.Library) => boolean) => {
    const { libraries, servers } = useAppContext()
    const saved = useSyncExternalStore(subscribe, () => load(storageKey))

    const options = useMemo(
        () => libraries.filter(filter).map((lib) => ({ label: libraryLabel(lib, servers), value: lib.id })),
        // filter is a constant per caller.
        // eslint-disable-next-line react-hooks/exhaustive-deps
        [libraries, servers]
    )

    const value = options.some((option) => option.value === saved) ? saved : (options[0]?.value ?? '')

    const setValue = useCallback(
        (next: string) => {
            save(storageKey, next)
            listeners.forEach((listener) => listener())
        },
        [storageKey]
    )

    return { options, setValue, value }
}

const canAddSongs = (library: model.Library) => library.capabilities.addSongs

// useDownloadTarget is the library charts are downloaded into.
export const useDownloadTarget = () => useLibraryChoice('findChartsDownloadTarget', canAddSongs)
