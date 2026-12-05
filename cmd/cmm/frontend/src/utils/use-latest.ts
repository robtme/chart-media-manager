import { useCallback, useEffect, useMemo, useRef } from 'react'

import { errorMessage } from './errors'
import { useToast } from './use-toast'

// A call Wails can cancel, so a superseded one stops working in Go too.
type Call<T> = Promise<T> & { cancel?: () => void }

type LatestOptions<T> = {
    // failure prefixes the error toast, e.g. "Failed to load logs"; without it errors are only dropped.
    failure?: string
    // onError sets the state a failed call leaves, e.g. an empty list.
    onError?: (err: unknown) => void
    onResult: (value: T) => void
    setBusy?: (busy: boolean) => void
}

// useLatest runs calls of which only the newest counts, e.g. a search typed over an earlier one:
// starting one cancels the one before, and a superseded call's result, error and busy flag are dropped.
// Unmounting cancels the last. run resolves to whether the call's result was used.
export const useLatest = () => {
    const toast = useToast()
    const seq = useRef(0)
    const inflight = useRef<{ cancel?: () => void } | null>(null)

    const cancel = useCallback(() => {
        seq.current++
        inflight.current?.cancel?.()
        inflight.current = null
    }, [])

    useEffect(() => cancel, [cancel])

    const run = useCallback(
        async <T>(call: () => Call<T>, { failure, onError, onResult, setBusy }: LatestOptions<T>) => {
            cancel()
            const current = seq.current
            const promise = call()
            inflight.current = promise
            setBusy?.(true)

            try {
                const value = await promise
                if (current !== seq.current) return false
                onResult(value)
                return true
            } catch (err) {
                if (current !== seq.current) return false
                if (failure) toast.error(`${failure}: ${errorMessage(err)}`)
                onError?.(err)
                return false
            } finally {
                if (current === seq.current) {
                    inflight.current = null
                    setBusy?.(false)
                }
            }
        },
        [cancel, toast]
    )

    return useMemo(() => ({ cancel, run }), [cancel, run])
}
