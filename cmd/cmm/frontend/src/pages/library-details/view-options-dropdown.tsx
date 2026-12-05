import { MenuHeading, MenuItem, MenuSection } from '@headlessui/react'
import { ChevronDownIcon, Squares2X2Icon } from '@heroicons/react/24/outline'
import { FC } from 'react'

import { DropdownMenu } from '@components/common/dropdown-menu'

import { SortKey, sortOptions } from './song-filters'
import { itemClass, ToggleItem } from './toggle-item'

type ViewOptionsDropdownProps = {
    groupByAlbum: boolean
    onCollapseAll: () => void
    onExpandAll: () => void
    onGroupByAlbumChange: (val: boolean) => void
    onSortChange: (val: SortKey) => void
    onSortDescChange: (val: boolean) => void
    sort: SortKey
    sortDesc: boolean
}

export const ViewOptionsDropdown: FC<ViewOptionsDropdownProps> = ({
    groupByAlbum,
    onCollapseAll,
    onExpandAll,
    onGroupByAlbumChange,
    onSortChange,
    onSortDescChange,
    sort,
    sortDesc,
}) => (
    <DropdownMenu
        button={{
            children: (
                <>
                    View Options
                    <ChevronDownIcon aria-hidden="true" className="-mr-1 ml-1.5 h-4 w-4" />
                </>
            ),
            icon: <Squares2X2Icon aria-hidden="true" className="h-4 w-4" />,
            size: 'sm',
        }}
        className="w-56"
    >
        <ToggleItem checked={groupByAlbum} label="Group by Album" onClick={() => onGroupByAlbumChange(!groupByAlbum)} />
        {/* Expanding and collapsing only means anything once songs are grouped; indented under the toggle's label. */}
        {groupByAlbum && (
            <>
                <MenuItem>
                    <button className={`${itemClass} pl-11`} onClick={onExpandAll} type="button">
                        Expand All
                    </button>
                </MenuItem>
                <MenuItem>
                    <button className={`${itemClass} pl-11`} onClick={onCollapseAll} type="button">
                        Collapse All
                    </button>
                </MenuItem>
            </>
        )}
        <MenuSection className="border-t border-gray-100 dark:border-gray-700">
            <MenuHeading className="label-caps px-4 pb-1 pt-2">Sort By</MenuHeading>
            {sortOptions.map((opt) => (
                <ToggleItem
                    checked={sort === opt.key}
                    key={opt.key}
                    label={opt.label}
                    onClick={() => onSortChange(opt.key)}
                    round
                />
            ))}
            <ToggleItem checked={sortDesc} label="Descending" onClick={() => onSortDescChange(!sortDesc)} />
        </MenuSection>
    </DropdownMenu>
)
