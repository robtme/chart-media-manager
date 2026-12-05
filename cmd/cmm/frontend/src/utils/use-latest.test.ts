import { beforeEach, describe, expect, it, vi } from 'vitest'

const toastError = vi.fn()

// The hook only needs refs and stable callbacks, so React's are stood in for to call it without a renderer.
vi.mock('react', () => ({
    useCallback: <T>(fn: T) => fn,
    useEffect: () => undefined,
    useMemo: <T>(fn: () => T) => fn(),
    useRef: <T>(current: T) => ({ current }),
}))
vi.mock('./use-toast', () => ({ useToast: () => ({ error: toastError }) }))

import { useLatest } from './use-latest'

const deferred = <T>() => {
    let resolve!: (value: T) => void
    let reject!: (reason: unknown) => void
    const promise = new Promise<T>((res, rej) => {
        resolve = res
        reject = rej
    })
    return { cancel: vi.fn(), promise, reject, resolve }
}

const call = <T>(d: ReturnType<typeof deferred<T>>) => Object.assign(d.promise, { cancel: d.cancel })

describe('useLatest', () => {
    beforeEach(() => toastError.mockClear())

    it("drops a superseded call's result and cancels it", async () => {
        const latest = useLatest()
        const first = deferred<string>()
        const second = deferred<string>()
        const onResult = vi.fn()

        const firstRun = latest.run(() => call(first), { onResult })
        const secondRun = latest.run(() => call(second), { onResult })
        first.resolve('old')
        second.resolve('new')

        expect(await firstRun).toBe(false)
        expect(await secondRun).toBe(true)
        expect(first.cancel).toHaveBeenCalledOnce()
        expect(onResult).toHaveBeenCalledExactlyOnceWith('new')
    })

    it("drops a superseded call's error without a toast", async () => {
        const latest = useLatest()
        const first = deferred<string>()
        const second = deferred<string>()
        const onError = vi.fn()

        const firstRun = latest.run(() => call(first), { failure: 'Failed', onError, onResult: vi.fn() })
        void latest.run(() => call(second), { onResult: vi.fn() })
        first.reject(new Error('canceled'))

        expect(await firstRun).toBe(false)
        expect(toastError).not.toHaveBeenCalled()
        expect(onError).not.toHaveBeenCalled()
    })

    it("toasts and reports the newest call's error", async () => {
        const latest = useLatest()
        const only = deferred<string>()
        const onError = vi.fn()

        const run = latest.run(() => call(only), { failure: 'Failed', onError, onResult: vi.fn() })
        only.reject(new Error('boom'))

        expect(await run).toBe(false)
        expect(toastError).toHaveBeenCalledExactlyOnceWith('Failed: boom')
        expect(onError).toHaveBeenCalledOnce()
    })

    it('drops the in-flight result when cancelled', async () => {
        const latest = useLatest()
        const only = deferred<string>()
        const onResult = vi.fn()
        const setBusy = vi.fn()

        const run = latest.run(() => call(only), { onResult, setBusy })
        latest.cancel()
        only.resolve('late')

        expect(await run).toBe(false)
        expect(only.cancel).toHaveBeenCalledOnce()
        expect(onResult).not.toHaveBeenCalled()
        expect(setBusy).toHaveBeenCalledExactlyOnceWith(true)
    })
})
