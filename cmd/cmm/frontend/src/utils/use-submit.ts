import { useCallback, useState } from 'react'

import { errorMessage } from './errors'

// useSubmit runs a form's action with its busy flag, showing a failure in the form rather than a toast.
// The action returns false to stop quietly, e.g. when the user declines a prompt. submit resolves to
// whether the action went through.
export const useSubmit = () => {
    const [busy, setBusy] = useState(false)
    const [error, setError] = useState('')

    const submit = useCallback(async (action: () => Promise<unknown>, failure?: string) => {
        setError('')
        setBusy(true)
        try {
            return (await action()) !== false
        } catch (err) {
            setError(failure ? `${failure}: ${errorMessage(err)}` : errorMessage(err))
            return false
        } finally {
            setBusy(false)
        }
    }, [])

    return { busy, error, setError, submit }
}
