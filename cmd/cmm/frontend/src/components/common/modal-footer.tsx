import { FC } from 'react'

import { Button } from './button'

type ModalFooterProps = {
    confirmDisabled?: boolean
    confirmLabel: string
    confirmVariant?: 'danger' | 'primary'
    loading?: boolean
    loadingLabel?: string
    onCancel: () => void
    onConfirm: () => void
}

export const ModalFooter: FC<ModalFooterProps> = ({
    confirmDisabled,
    confirmLabel,
    confirmVariant = 'primary',
    loading,
    loadingLabel,
    onCancel,
    onConfirm,
}) => (
    <div className="gap-2 sm:flex sm:flex-row-reverse">
        <Button
            className="w-full sm:w-auto"
            disabled={confirmDisabled}
            loading={loading}
            onClick={onConfirm}
            variant={confirmVariant}
        >
            {loading && loadingLabel ? loadingLabel : confirmLabel}
        </Button>
        <Button className="mt-3 w-full sm:mt-0 sm:w-auto" onClick={onCancel} variant="secondary">
            Cancel
        </Button>
    </div>
)
