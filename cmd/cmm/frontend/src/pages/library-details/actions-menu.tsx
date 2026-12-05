import { MenuItem } from '@headlessui/react'
import { EllipsisVerticalIcon } from '@heroicons/react/24/outline'
import { FC, Fragment, ReactNode } from 'react'

import { DropdownMenu } from '@components/common/dropdown-menu'

import { Action } from './use-library-actions'

type ActionsMenuProps = {
    actions: Action[]
    // icon and label default to the library's Actions menu; the Share menu overrides them.
    icon?: ReactNode
    label?: string
    variant?: 'secondary' | 'success'
}

export const ActionsMenu: FC<ActionsMenuProps> = ({
    actions,
    icon = <EllipsisVerticalIcon aria-hidden="true" className="h-4 w-4" />,
    label = 'Actions',
    variant = 'secondary',
}) => (
    <DropdownMenu
        button={{
            children: label,
            icon,
            size: 'sm',
            variant,
        }}
        className="w-56"
    >
        {actions.map((action) => {
            const disabled = action.disabled || action.busy
            return (
                <Fragment key={action.label}>
                    {action.separator && <div className="my-1 border-t border-gray-100 dark:border-gray-700" />}
                    <MenuItem disabled={disabled}>
                        <button
                            className={`flex w-full items-center px-4 py-2 text-left text-sm transition-colors duration-200 disabled:opacity-50 ${
                                action.danger
                                    ? 'text-red-700 data-focus:bg-red-50 data-focus:text-red-900 dark:text-red-400 dark:data-focus:bg-red-900/30 dark:data-focus:text-red-100'
                                    : 'text-gray-700 data-focus:bg-sky-50 data-focus:text-sky-900 dark:text-gray-300 dark:data-focus:bg-sky-900/30 dark:data-focus:text-sky-100'
                            }`}
                            disabled={disabled}
                            onClick={action.onClick}
                            type="button"
                        >
                            <action.icon
                                aria-hidden="true"
                                className={`mr-3 h-5 w-5 shrink-0 ${action.iconClass ?? (action.danger ? 'text-red-400' : 'text-sky-400')} ${
                                    action.busy ? (action.busyClass ?? '') : ''
                                }`}
                            />
                            {action.label}
                        </button>
                    </MenuItem>
                </Fragment>
            )
        })}
    </DropdownMenu>
)
