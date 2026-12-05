import { describe, expect, it, vi } from 'vitest'

import * as model from '@wails/pkg/model/models'

import { items } from './bindings'

const { identify, scanLibrary, setResults } = vi.hoisted(() => ({
    identify: vi.fn(),
    scanLibrary: vi.fn(),
    setResults: vi.fn(),
}))

// The hook only needs refs and state setters, so React's are stood in for to call it without a renderer.
vi.mock('react', () => ({
    useRef: <T>(current: T) => ({ current }),
    useState: <T>(initial: T) => [initial, setResults],
}))
vi.mock('./use-run', () => ({ useRun: () => async (fn: () => Promise<unknown>) => (await fn(), true) }))
vi.mock('./use-toast', () => ({ useToast: () => ({ info: vi.fn() }) }))
vi.mock('@wails/cmd/cmm/app', () => ({
    ExecuteCleanup: vi.fn(),
    IdentifySongsToArchive: identify,
    ScanLibrary: scanLibrary,
}))

import { useCleanup } from './use-cleanup'

const deferred = <T>() => {
    let resolve!: (value: T) => void
    const promise = new Promise<T>((res) => {
        resolve = res
    })
    return { promise, resolve }
}

describe('useCleanup', () => {
    it("shows the newest toggle's result even when an older one resolves last", async () => {
        const songA = new model.Song({ id: 'a' })
        const songB = new model.Song({ id: 'b' })
        scanLibrary.mockResolvedValue(model.ScanResults.createFrom({ invalidSongs: [], validSongs: [songA, songB] }))

        const first = deferred<model.Song[]>()
        const second = deferred<model.Song[]>()
        identify.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)

        const cleanup = useCleanup([], vi.fn())
        await cleanup.scan()

        const a = cleanup.reflectAllowlist('a')
        const b = cleanup.reflectAllowlist('b')
        second.resolve([songB])
        await b
        first.resolve([songA])
        await a

        const shown = setResults.mock.calls.at(-1)?.[0] as model.ScanResults
        expect(items(shown.songsToArchive).map((s) => s.id)).toEqual(['b'])
    })
})
