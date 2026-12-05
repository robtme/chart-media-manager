import { Dialog, DialogBackdrop, DialogPanel, DialogTitle } from '@headlessui/react'
import { XMarkIcon } from '@heroicons/react/24/outline'
import { FC, ReactNode } from 'react'

type ModalProps = {
    children: ReactNode
    description?: string
    footer?: ReactNode
    // icon renders beside the title, for confirmation-style dialogs.
    icon?: ReactNode
    onClose: () => void
    open: boolean
    size?: '4xl' | 'lg' | 'md'
    title: string
}

const sizeClasses = {
    '4xl': 'sm:max-w-4xl',
    'lg': 'sm:max-w-lg',
    'md': 'sm:max-w-md',
}

export const Modal: FC<ModalProps> = ({ children, description, footer, icon, onClose, open, size = 'lg', title }) => (
    <Dialog className="relative z-50" onClose={onClose} open={open}>
        <DialogBackdrop
            className="fixed inset-0 bg-gray-500/50 dark:bg-black/50 transition-opacity data-closed:opacity-0"
            transition
        />
        <div className="fixed inset-0 z-10 overflow-y-auto">
            <div className="flex min-h-full items-end justify-center p-4 text-center sm:items-center sm:p-0">
                <DialogPanel
                    className={`relative transform overflow-hidden rounded-xl border bg-white px-4 pb-4 pt-5 text-left shadow-xl transition-all data-closed:translate-y-4 data-closed:scale-95 data-closed:opacity-0 dark:border-gray-700 dark:bg-gray-800 sm:my-8 sm:w-full sm:p-6 ${sizeClasses[size]}`}
                    transition
                >
                    <div className="absolute right-0 top-0 hidden pr-4 pt-4 sm:block">
                        <button
                            aria-label="Close dialog"
                            className="rounded-lg bg-white text-gray-400 transition-colors hover:text-gray-500 focus:outline-hidden dark:bg-gray-800"
                            onClick={onClose}
                            type="button"
                        >
                            <XMarkIcon aria-hidden="true" className="h-6 w-6" />
                        </button>
                    </div>

                    <div className="w-full sm:flex sm:items-start">
                        {icon && (
                            <div className="mx-auto flex h-12 w-12 shrink-0 items-center justify-center rounded-full bg-sky-100 dark:bg-sky-900/40 sm:mx-0 sm:mr-4 sm:h-10 sm:w-10">
                                {icon}
                            </div>
                        )}
                        <div className="mt-3 w-full text-center sm:mt-0 sm:text-left">
                            <DialogTitle
                                as="h3"
                                className="text-lg font-semibold leading-6 text-gray-900 dark:text-gray-100"
                            >
                                {title}
                            </DialogTitle>
                            {description && (
                                <p className="mt-2 text-sm text-gray-500 dark:text-gray-400">{description}</p>
                            )}

                            <div className="mt-4">{children}</div>
                        </div>
                    </div>

                    {footer && <div className="mt-5 sm:mt-4">{footer}</div>}
                </DialogPanel>
            </div>
        </div>
    </Dialog>
)
