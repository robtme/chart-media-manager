import { Popover, PopoverButton, PopoverPanel } from '@headlessui/react'
import { ChevronDownIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'

import { Button } from '@components/common/button'
import { SourceLogo } from '@components/common/source-logo'
import * as model from '@wails/pkg/model/models'

import { allSources } from './search'

type SourcesDropdownProps = {
    onChange: (sources: model.Source[]) => void
    sources: model.Source[]
}

// SourcesDropdown picks which chart sources a search covers. It stays open while ticking, and the last
// source can't be unticked, since a search needs one.
export const SourcesDropdown: FC<SourcesDropdownProps> = ({ onChange, sources }) => {
    const toggle = (source: model.Source) =>
        onChange(
            sources.includes(source)
                ? sources.filter((s) => s !== source)
                : allSources.filter((s) => s === source || sources.includes(s))
        )

    return (
        <Popover className="relative">
            <PopoverButton
                as={Button}
                icon={<ChevronDownIcon aria-hidden="true" className="h-4 w-4" />}
                size="sm"
                title="Sources to search"
                variant="secondary"
            >
                {sources.length === allSources.length ? 'All sources' : sources.join(', ')}
            </PopoverButton>

            <PopoverPanel
                anchor={{ gap: 8, to: 'bottom end' }}
                className="z-20 w-48 overflow-hidden rounded-xl border bg-white shadow-lg ring-1 ring-black/5 transition duration-100 ease-out focus:outline-hidden data-closed:scale-95 data-closed:opacity-0 dark:border-gray-700 dark:bg-gray-800"
                transition
            >
                {allSources.map((source) => {
                    const checked = sources.includes(source)

                    return (
                        <label
                            className="flex cursor-pointer items-center gap-3 px-4 py-2 text-sm text-gray-700 hover:bg-sky-50 has-disabled:cursor-default has-disabled:opacity-60 dark:text-gray-300 dark:hover:bg-sky-900/30"
                            key={source}
                        >
                            <input
                                checked={checked}
                                className="h-4 w-4 rounded-sm border-gray-300 text-sky-600 focus:ring-sky-500 dark:border-gray-600 dark:bg-gray-700"
                                disabled={checked && sources.length === 1}
                                onChange={() => toggle(source)}
                                type="checkbox"
                            />
                            <SourceLogo className="h-4 w-4" decorative source={source} />
                            {source}
                        </label>
                    )
                })}
            </PopoverPanel>
        </Popover>
    )
}
