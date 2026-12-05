import { Menu, MenuButton, MenuItems, Transition } from '@headlessui/react'
import { ComponentProps, FC, Fragment, ReactNode } from 'react'

import { Button } from './button'

type DropdownMenuProps = {
    // align picks the button edge the panel lines up with; right by default.
    align?: 'left' | 'right'
    // button configures the secondary Button that opens the menu.
    button: ComponentProps<typeof Button>
    children: ReactNode
    // className sizes the panel, e.g. "w-56 py-1".
    className: string
}

export const DropdownMenu: FC<DropdownMenuProps> = ({ align = 'right', button, children, className }) => (
    <Menu as="div" className="relative inline-block text-left">
        <MenuButton as={Button} variant="secondary" {...button} />

        <Transition
            as={Fragment}
            enter="transition ease-out duration-100"
            enterFrom="transform opacity-0 scale-95"
            enterTo="transform opacity-100 scale-100"
            leave="transition ease-in duration-75"
            leaveFrom="transform opacity-100 scale-100"
            leaveTo="transform opacity-0 scale-95"
        >
            <MenuItems
                className={`absolute z-20 mt-2 ${align === 'left' ? 'left-0 origin-top-left' : 'right-0 origin-top-right'} overflow-hidden rounded-xl border bg-white shadow-lg ring-1 ring-black/5 focus:outline-hidden dark:border-gray-700 dark:bg-gray-800 ${className}`}
            >
                {children}
            </MenuItems>
        </Transition>
    </Menu>
)
