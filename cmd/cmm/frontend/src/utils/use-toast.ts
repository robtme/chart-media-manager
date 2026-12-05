import { useMemo } from 'react'

import { useToastContext } from '@context/toast/context'

// Wraps the toast context so callers write toast.error(msg) rather than passing a type.
export const useToast = () => {
    const { show } = useToastContext()

    return useMemo(
        () => ({
            error: (message: string, duration?: number) => show(message, 'error', duration),
            info: (message: string, duration?: number) => show(message, 'info', duration),
            success: (message: string, duration?: number) => show(message, 'success', duration),
        }),
        [show]
    )
}
