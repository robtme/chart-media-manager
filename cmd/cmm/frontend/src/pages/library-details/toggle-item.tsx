import { MenuItem } from '@headlessui/react'
import { CheckIcon } from '@heroicons/react/24/outline'
import { FC, ReactNode } from 'react'

export const itemClass =
    'flex w-full items-center px-4 py-2 text-sm text-gray-700 transition-colors duration-200 data-focus:bg-sky-50 disabled:opacity-50 dark:text-gray-300 dark:data-focus:bg-sky-900/30'

const Check: FC<{ checked: boolean; round?: boolean }> = ({ checked, round }) => (
    <span
        aria-hidden="true"
        className={`mr-3 flex h-4 w-4 items-center justify-center border ${round ? 'rounded-full' : 'rounded-sm'} ${
            checked ? 'border-sky-600 bg-sky-600' : 'border-gray-300 dark:border-gray-600 dark:bg-gray-700'
        }`}
    >
        {checked && <CheckIcon className="h-3 w-3 text-white" />}
    </span>
)

export const ToggleItem: FC<{
    checked: boolean
    label: string
    onClick: () => void
    round?: boolean
    // trailing sits at the item's far end, e.g. a count.
    trailing?: ReactNode
}> = ({ checked, label, onClick, round, trailing }) => (
    <MenuItem>
        <button aria-checked={checked} className={itemClass} onClick={onClick} role="menuitemcheckbox" type="button">
            <Check checked={checked} round={round} />
            {label}
            {trailing !== undefined && <span className="ml-auto pl-3 text-xs text-gray-400">{trailing}</span>}
        </button>
    </MenuItem>
)
