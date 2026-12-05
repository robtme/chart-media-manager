import { Transition } from '@headlessui/react'
import { FC, useState } from 'react'

import { useToastContext } from '@context/toast/context'

const toastStyles = {
    error: 'bg-red-700',
    info: 'bg-gray-900',
    success: 'bg-gray-900',
}

export const ToastBanner: FC = () => {
    const { toast } = useToastContext()
    // The last toast stays rendered after it's dismissed, so it can fade out rather than vanish.
    const [shown, setShown] = useState(toast)
    if (toast && toast !== shown) setShown(toast)

    return (
        <Transition
            enter="transition-opacity duration-200 ease-out motion-reduce:transition-none"
            enterFrom="opacity-0"
            enterTo="opacity-100"
            leave="transition-opacity duration-300 ease-in motion-reduce:transition-none"
            leaveFrom="opacity-100"
            leaveTo="opacity-0"
            show={!!toast}
        >
            {/* Centred on the whole window, over the sidebar too, like a native notification. */}
            <div className="pointer-events-none fixed inset-x-0 bottom-0 z-50 sm:flex sm:justify-center sm:px-6 sm:pb-5 lg:px-8">
                {shown && (
                    <div
                        className={`pointer-events-auto flex items-center justify-between gap-x-6 px-6 py-2.5 sm:rounded-xl sm:px-3.5 sm:py-3 ${toastStyles[shown.type]}`}
                        role={shown.type === 'error' ? 'alert' : 'status'}
                    >
                        <p className="text-sm leading-6 text-white">{shown.message}</p>
                    </div>
                )}
            </div>
        </Transition>
    )
}
