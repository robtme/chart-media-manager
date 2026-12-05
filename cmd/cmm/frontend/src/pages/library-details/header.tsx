import { ArrowPathIcon, BoltIcon, PlusIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'

import { Badge } from '@components/common/badge'
import { Button } from '@components/common/button'
import { libraryVariant } from '@utils/libraries'
import * as model from '@wails/pkg/model/models'

import { ActionsMenu } from './actions-menu'
import { Action } from './use-library-actions'

type HeaderProps = {
    actions: Action[]
    adding: boolean
    indexing: boolean
    library: model.Library
    onAddSongs: () => void
    onIndex: () => void
    shareActions: Action[]
}

export const Header: FC<HeaderProps> = ({ actions, adding, indexing, library, onAddSongs, onIndex, shareActions }) => {
    const can = library.capabilities

    return (
        <div className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-center">
            <div>
                <div className="flex items-center gap-2">
                    <h2 className="text-xl font-bold text-gray-900 dark:text-gray-100">{library.name}</h2>
                    <Badge variant={libraryVariant(library)}>{library.type}</Badge>
                </div>
                <p className="text-xs text-gray-500 dark:text-gray-400">{library.path}</p>
            </div>
            {library && (
                <div className="flex flex-wrap gap-2">
                    <Button
                        icon={
                            <ArrowPathIcon aria-hidden="true" className={`h-4 w-4 ${indexing ? 'animate-spin' : ''}`} />
                        }
                        loading={indexing}
                        onClick={onIndex}
                        size="sm"
                    >
                        {indexing ? 'Indexing...' : 'Index'}
                    </Button>

                    {can.addSongs && (
                        <Button
                            icon={<PlusIcon aria-hidden="true" className="h-4 w-4" />}
                            loading={adding}
                            onClick={onAddSongs}
                            size="sm"
                        >
                            {adding ? 'Adding...' : 'Add Songs'}
                        </Button>
                    )}

                    {shareActions.length > 0 && (
                        <ActionsMenu
                            actions={shareActions}
                            icon={<BoltIcon aria-hidden="true" className="h-4 w-4" />}
                            label="Share"
                            variant="success"
                        />
                    )}

                    <ActionsMenu actions={actions} />
                </div>
            )}
        </div>
    )
}
