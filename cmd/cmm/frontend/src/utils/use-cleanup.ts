import { useRef, useState } from 'react'

import { ExecuteCleanup, IdentifySongsToArchive, ScanLibrary } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { items } from './bindings'
import { useRun } from './use-run'
import { useToast } from './use-toast'

export type Cleanup = ReturnType<typeof useCleanup>

// useCleanup runs a cleanup of the given libraries (every library when none) in two steps: a scan that
// lists what it would archive, then archiving it. onArchived refreshes whatever the page shows.
export const useCleanup = (libraryIDs: string[], onArchived: () => void) => {
    const run = useRun()
    const toast = useToast()
    const [scanning, setScanning] = useState(false)
    const [archiving, setArchiving] = useState(false)
    const [results, setResults] = useState<model.ScanResults | null>(null)
    // The newest results, so allowlist toggles in quick succession build on one another.
    const latest = useRef<model.ScanResults | null>(null)
    const songsToArchive = items(results?.songsToArchive)

    const show = (next: model.ScanResults | null) => {
        latest.current = next
        setResults(next)
    }

    const scan = async () => {
        show(null)
        await run(
            async () => {
                const res = await ScanLibrary(libraryIDs)
                show(res)

                const unreachable = res?.unavailable ?? []
                if (unreachable.length > 0) {
                    const missed = unreachable.length === 1 ? "it wasn't" : "they weren't"
                    toast.info(`Couldn't reach ${unreachable.join(', ')}, so ${missed} checked.`)
                }
            },
            { failure: 'Scan failed', setBusy: setScanning }
        )
    }

    // archive resolves to whether the songs were archived.
    const archive = async () => {
        if (songsToArchive.length === 0) return false

        const ok = await run(() => ExecuteCleanup(libraryIDs), {
            failure: 'Cleanup failed',
            setBusy: setArchiving,
            success: 'Cleanup complete',
        })
        if (!ok) return false

        show(null)
        onArchived()
        return true
    }

    // reflectAllowlist updates the preview for a song just allowlisted or unallowlisted, including which
    // songs it would archive.
    const reflectAllowlist = async (songID: string) => {
        const current = latest.current
        if (!current) return

        const flip = (song: model.Song) =>
            song.id === songID ? model.Song.createFrom({ ...song, allowlisted: !song.allowlisted }) : song
        const validSongs = items(current.validSongs).map(flip)
        const invalidSongs = items(current.invalidSongs).map(flip)
        const flipped = model.ScanResults.createFrom({ ...current, invalidSongs, validSongs })
        show(flipped)

        let toArchive: model.Song[]
        try {
            toArchive = items(await IdentifySongsToArchive(validSongs, invalidSongs))
        } catch (err) {
            // The flip isn't reflected in what the cleanup would archive, so the preview goes back.
            if (latest.current === flipped) show(current)
            throw err
        }
        // A later toggle recomputes from these results, so only the newest answer is shown.
        if (latest.current === flipped) show(model.ScanResults.createFrom({ ...flipped, songsToArchive: toArchive }))
    }

    return { archive, archiving, reflectAllowlist, results, scan, scanning, songsToArchive }
}
