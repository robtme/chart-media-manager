import { FC, ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react'

import { Toast, ToastContext, ToastType } from './context'

export const ToastProvider: FC<{ children: ReactNode }> = ({ children }) => {
    const [toast, setToast] = useState<Toast | null>(null)
    const timer = useRef<number | undefined>(undefined)

    // One timer for the one visible toast, so an earlier toast's timer can't hide a later one early. A
    // duration of 0 keeps the toast up until the next one replaces it.
    const show = useCallback((message: string, type: ToastType = 'info', duration = 3000) => {
        window.clearTimeout(timer.current)
        setToast({ message, type })
        if (duration > 0) timer.current = window.setTimeout(() => setToast(null), duration)
    }, [])

    useEffect(() => () => window.clearTimeout(timer.current), [])

    const value = useMemo(() => ({ show, toast }), [show, toast])

    return <ToastContext.Provider value={value}>{children}</ToastContext.Provider>
}
