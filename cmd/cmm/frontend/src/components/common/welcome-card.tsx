import { FolderPlusIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'

import { useAppContext } from '@context/app/context'

import { Button } from './button'

// WelcomeCard points a user with no library at creating one.
export const WelcomeCard: FC<{ onCreate: () => void }> = ({ onCreate }) => {
    const { libraries, librariesLoaded } = useAppContext()
    if (!librariesLoaded || libraries.length > 0) return null

    return (
        <div className="mb-4 flex flex-col gap-4 rounded-xl bg-sky-50 p-5 ring-1 ring-sky-200 sm:flex-row sm:items-center dark:bg-sky-900/30 dark:ring-sky-800">
            <FolderPlusIcon aria-hidden="true" className="h-10 w-10 shrink-0 text-sky-500" />
            <div className="flex-1">
                <h2 className="text-base font-semibold text-sky-900 dark:text-sky-100">
                    Welcome to Chart Media Manager
                </h2>
                <p className="mt-1 text-sm text-sky-800 dark:text-sky-300">
                    Create a library, the folder your songs live in, to download charts into.
                </p>
            </div>
            <Button icon={<FolderPlusIcon aria-hidden="true" className="h-4 w-4" />} onClick={onCreate}>
                Create library
            </Button>
        </div>
    )
}
