import { useCallback } from 'react'

import { ErrorCode, errorCode, errorMessage } from './errors'
import { useToast } from './use-toast'

type RunOptions = {
    // failure prefixes the error toast, e.g. "Failed to delete song".
    failure: string
    // onError handles an error itself, e.g. by asking to retry, returning true to skip the toast.
    onError?: (message: string, code?: ErrorCode) => boolean | Promise<boolean>
    setBusy?: (busy: boolean) => void
    success?: string
}

// useRun wraps an action with its busy flag and toasts, so each handler only says what it does. It
// resolves to whether the action succeeded.
export const useRun = () => {
    const toast = useToast()

    return useCallback(
        async (action: () => Promise<unknown>, { failure, onError, setBusy, success }: RunOptions) => {
            setBusy?.(true)
            try {
                await action()
                if (success) toast.success(success)
                return true
            } catch (err) {
                const message = errorMessage(err)
                if (!(await onError?.(message, errorCode(err)))) toast.error(`${failure}: ${message}`)
                return false
            } finally {
                setBusy?.(false)
            }
        },
        [toast]
    )
}
