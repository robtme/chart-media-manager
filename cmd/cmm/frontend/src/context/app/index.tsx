import { Events } from '@wailsio/runtime'
import { FC, ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react'

import { items } from '@utils/bindings'
import { errorMessage } from '@utils/errors'
import { useLatest } from '@utils/use-latest'
import { useToast } from '@utils/use-toast'
import {
    FindLibraries,
    FindServers,
    GetIconNames,
    GetOnyxStatus,
    GetSettings,
    SyncServerLibraries,
} from '@wails/cmd/cmm/app'
import { ProgressEvent } from '@wails/cmd/cmm/models'
import * as model from '@wails/pkg/model/models'

import { AppContext } from './context'

const progressIntervalMS = 100

// Progress arrives once per song; rendering each event stalls the UI on large syncs. The newest value
// is applied on a trailing timer, so the bar never stalls below the real count.
const useThrottledProgress = () => {
    const [progress, setProgress] = useState<Record<string, ProgressEvent>>({})
    const lastApplied = useRef<Record<string, number>>({})
    const pending = useRef<Record<string, number>>({})

    const update = useCallback((libraryID: string, value: ProgressEvent | null) => {
        window.clearTimeout(pending.current[libraryID])
        delete pending.current[libraryID]

        if (!value) {
            delete lastApplied.current[libraryID]
            setProgress(({ [libraryID]: _removed, ...rest }) => rest)
            return
        }

        const apply = () => {
            lastApplied.current[libraryID] = Date.now()
            setProgress((prev) => ({ ...prev, [libraryID]: value }))
        }

        const wait = progressIntervalMS - (Date.now() - (lastApplied.current[libraryID] ?? 0))
        if (wait <= 0 || value.current === value.total) {
            apply()
        } else {
            pending.current[libraryID] = window.setTimeout(apply, wait)
        }
    }, [])

    return [progress, update] as const
}

export const AppProvider: FC<{ children: ReactNode }> = ({ children }) => {
    const toast = useToast()
    const [libraries, setLibraries] = useState<model.Library[]>([])
    const [librariesLoaded, setLibrariesLoaded] = useState(false)
    const [iconNames, setIconNames] = useState<Record<string, string>>({})
    const [servers, setServers] = useState<model.Server[]>([])
    const [serversLoaded, setServersLoaded] = useState(false)
    const [settings, setSettings] = useState<model.Settings | null>(null)
    const [onyxStatus, setOnyxStatus] = useState<model.OnyxStatus | null>(null)
    const [syncProgress, setSyncProgress] = useThrottledProgress()
    const [restoreProgress, setRestoreProgress] = useThrottledProgress()
    const [difficultyProgress, setDifficultyProgress] = useThrottledProgress()
    const librariesCall = useLatest()
    const settingsCall = useLatest()
    const iconNamesCall = useLatest()
    const onyxCall = useLatest()
    // refreshServers is several calls in a row; a newer refresh makes an older one stop between them.
    const serversSeq = useRef(0)

    const theme = settings?.theme || 'system'

    const refreshSettings = useCallback(async () => {
        await settingsCall.run(GetSettings, { failure: 'Failed to load settings', onResult: setSettings })
    }, [settingsCall])

    useEffect(() => {
        void refreshSettings()
    }, [refreshSettings])

    useEffect(() => {
        const root = window.document.documentElement
        const media = window.matchMedia('(prefers-color-scheme: dark)')
        const apply = () => {
            root.classList.remove('light', 'dark')
            root.classList.add(theme === 'system' ? (media.matches ? 'dark' : 'light') : theme)
        }

        apply()
        if (theme !== 'system') return

        media.addEventListener('change', apply)
        return () => media.removeEventListener('change', apply)
    }, [theme])

    useEffect(() => {
        void iconNamesCall.run(GetIconNames, {
            failure: 'Failed to load icon names',
            onResult: (names) => setIconNames(names as Record<string, string>),
        })
    }, [iconNamesCall])

    // Subscribed before loading, and an event wins over the load, so a status change is never lost or undone.
    useEffect(() => {
        let heard = false
        const off = Events.On('onyxStatus', ({ data }) => {
            heard = true
            setOnyxStatus(data)
        })
        void onyxCall.run(GetOnyxStatus, {
            failure: 'Failed to load Onyx status',
            onResult: (status) => {
                if (!heard) setOnyxStatus(status)
            },
        })
        return off
    }, [onyxCall])

    // Subscribed here rather than in a page, so progress keeps updating while its library isn't open.
    useEffect(() => {
        const syncOff = Events.On('syncProgress', ({ data }) =>
            setSyncProgress(data.libraryID, data.total ? data : null)
        )
        const restoreOff = Events.On('restoreProgress', ({ data }) =>
            setRestoreProgress(data.libraryID, data.total ? data : null)
        )
        const difficultyOff = Events.On('difficultyProgress', ({ data }) =>
            setDifficultyProgress(data.libraryID, data.total ? data : null)
        )

        return () => {
            syncOff()
            restoreOff()
            difficultyOff()
        }
    }, [setDifficultyProgress, setRestoreProgress, setSyncProgress])

    const refreshLibraries = useCallback(async () => {
        await librariesCall.run(FindLibraries, {
            failure: 'Failed to load libraries',
            onResult: (libs) => {
                setLibraries(items(libs))
                setLibrariesLoaded(true)
            },
        })
    }, [librariesCall])

    // Refreshing a server's libraries gives each a library row, carrying the server's settings. An
    // unreachable server keeps its rows, without those settings, instead of failing the refresh. The
    // stored rows load first, so local libraries never wait on (or vanish with) a server.
    const refreshServers = useCallback(async () => {
        const current = ++serversSeq.current
        void refreshLibraries()
        try {
            const svs = items(await FindServers())
            if (current !== serversSeq.current) return
            setServers(svs)

            await Promise.all(
                svs.map((server) =>
                    // An unreachable server keeps its stored rows, so its failure is not surfaced.
                    SyncServerLibraries(server.id).catch(() => undefined)
                )
            )
            if (current !== serversSeq.current) return

            await refreshLibraries()
        } catch (err) {
            if (current === serversSeq.current) toast.error(`Failed to load servers: ${errorMessage(err)}`)
        } finally {
            setServersLoaded(true)
        }
    }, [refreshLibraries, toast])

    useEffect(() => {
        void refreshServers()
    }, [refreshServers])

    const value = useMemo(
        () => ({
            difficultyProgress,
            iconNames,
            libraries,
            librariesLoaded,
            onyxStatus,
            refreshLibraries,
            refreshServers,
            refreshSettings,
            restoreProgress,
            servers,
            serversLoaded,
            setDifficultyProgress,
            setRestoreProgress,
            setSyncProgress,
            settings,
            syncProgress,
        }),
        [
            difficultyProgress,
            iconNames,
            libraries,
            librariesLoaded,
            onyxStatus,
            refreshLibraries,
            refreshServers,
            refreshSettings,
            restoreProgress,
            servers,
            serversLoaded,
            setDifficultyProgress,
            setRestoreProgress,
            setSyncProgress,
            settings,
            syncProgress,
        ]
    )

    return <AppContext.Provider value={value}>{children}</AppContext.Provider>
}
