import { createContext, useContext } from 'react'

export type ToastType = 'error' | 'info' | 'success'

export type Toast = {
    message: string
    type: ToastType
}

type ToastState = {
    show: (message: string, type?: ToastType, duration?: number) => void
    toast: Toast | null
}

export const ToastContext = createContext<ToastState | undefined>(undefined)

export const useToastContext = () => {
    const context = useContext(ToastContext)
    if (context === undefined) {
        throw new Error('useToastContext must be used within a ToastProvider')
    }
    return context
}
