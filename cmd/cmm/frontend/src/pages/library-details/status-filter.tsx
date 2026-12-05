import { ChevronDownIcon, EyeIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'

import { DropdownMenu } from '@components/common/dropdown-menu'
import * as model from '@wails/pkg/model/models'

import { DownloadFilter } from './song-filters'
import { ToggleItem } from './toggle-item'

export type SongStatus = 'archived' | DownloadFilter

type StatusFilterProps = {
    archived: model.Song[]
    // hasArchive is false for libraries with no archive to show; hasDownloadState for catalogs listing
    // both downloaded and not-downloaded songs.
    hasArchive: boolean
    hasDownloadState: boolean
    onChange: (val: SongStatus) => void
    songs: model.Song[]
    value: SongStatus
}

// Picks which songs the table lists, each option carrying its count.
export const StatusFilter: FC<StatusFilterProps> = ({
    archived,
    hasArchive,
    hasDownloadState,
    onChange,
    songs,
    value,
}) => {
    const downloaded = songs.filter((s) => s.downloaded).length
    const options: { count: number; label: string; value: SongStatus }[] = [
        { count: songs.length, label: hasArchive ? 'Active' : 'All Songs', value: 'all' },
        ...(hasDownloadState
            ? [
                  { count: downloaded, label: 'Downloaded', value: 'downloaded' as const },
                  { count: songs.length - downloaded, label: 'Not Downloaded', value: 'notDownloaded' as const },
              ]
            : []),
        ...(hasArchive ? [{ count: archived.length, label: 'Archived', value: 'archived' as const }] : []),
    ]

    return (
        <DropdownMenu
            align="left"
            button={{
                children: (
                    <>
                        {options.find((opt) => opt.value === value)?.label}
                        <ChevronDownIcon aria-hidden="true" className="-mr-1 ml-1.5 h-4 w-4" />
                    </>
                ),
                icon: <EyeIcon aria-hidden="true" className="h-4 w-4" />,
                size: 'sm',
            }}
            className="w-56"
        >
            {options.map((opt) => (
                <ToggleItem
                    checked={value === opt.value}
                    key={opt.value}
                    label={opt.label}
                    onClick={() => onChange(opt.value)}
                    round
                    trailing={opt.count}
                />
            ))}
        </DropdownMenu>
    )
}
