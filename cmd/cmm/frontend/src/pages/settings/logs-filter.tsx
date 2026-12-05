import { Popover, PopoverButton, PopoverPanel } from '@headlessui/react'
import { FunnelIcon } from '@heroicons/react/24/outline'
import { FC, useState } from 'react'

import { Button } from '@components/common/button'
import { Input } from '@components/common/input'
import { Select } from '@components/common/select'
import { logLevels } from '@utils/names'
import * as model from '@wails/pkg/model/models'

type FilterDraft = {
    afterDate?: string
    afterTime?: string
    beforeDate?: string
    beforeTime?: string
    level?: string
}

// The inputs hold local wall time, while the backend compares in UTC.
const toISO = (date?: string, time?: string): string | undefined =>
    date ? new Date(`${date}T${time || '00:00'}`).toISOString() : undefined

const emptyDraft: FilterDraft = { afterTime: '00:00', beforeTime: '00:00' }

const DateTimeField: FC<{
    date?: string
    label: string
    onDate: (v: string) => void
    onTime: (v: string) => void
    time?: string
}> = ({ date, label, onDate, onTime, time }) => (
    <fieldset>
        <legend className="label-caps">{label}</legend>
        <div className="mt-1 flex gap-2">
            <Input
                aria-label={`${label} date`}
                className="flex-1"
                onChange={(e) => onDate(e.target.value)}
                type="date"
                value={date || ''}
            />
            <Input
                aria-label={`${label} time`}
                className="w-28"
                onChange={(e) => onTime(e.target.value)}
                type="time"
                value={time || ''}
            />
        </div>
    </fieldset>
)

type LogsFilterProps = {
    onApply: (filter: model.LogFilter) => void
}

// LogsFilter is the log filter's panel. A Popover rather than a menu, so Tab, Enter and the arrow keys
// work inside its fields.
export const LogsFilter: FC<LogsFilterProps> = ({ onApply }) => {
    const [filterDraft, setFilterDraft] = useState<FilterDraft>(emptyDraft)

    const handleApplyFilters = (close: () => void) => {
        onApply(
            new model.LogFilter({
                level: filterDraft.level || '',
                timeAfter: toISO(filterDraft.afterDate, filterDraft.afterTime),
                timeBefore: toISO(filterDraft.beforeDate, filterDraft.beforeTime),
            })
        )
        close()
    }

    const handleResetFilters = () => {
        setFilterDraft(emptyDraft)
        onApply(new model.LogFilter())
    }

    return (
        <Popover className="relative">
            <PopoverButton
                aria-label="Filter logs"
                as={Button}
                icon={<FunnelIcon aria-hidden="true" className="h-5 w-5" />}
                title="Filter"
                variant="secondary"
            />

            <PopoverPanel
                anchor={{ gap: 8, to: 'bottom end' }}
                className="z-20 w-80 rounded-xl border bg-white p-4 shadow-lg ring-1 ring-black/5 transition duration-100 ease-out focus:outline-hidden data-closed:scale-95 data-closed:opacity-0 dark:border-gray-700 dark:bg-gray-800 sm:w-96"
                transition
            >
                {({ close }) => (
                    <form
                        className="space-y-4"
                        onSubmit={(e) => {
                            e.preventDefault()
                            handleApplyFilters(close)
                        }}
                    >
                        <h3 className="text-sm font-semibold text-gray-900 dark:text-gray-100">Filter Options</h3>

                        <Select
                            label="Level"
                            labelClassName="label-caps"
                            onChange={(e) => setFilterDraft({ ...filterDraft, level: e.target.value })}
                            value={filterDraft.level || ''}
                        >
                            <option value="">Any Level</option>
                            {logLevels.map((level) => (
                                <option className="capitalize" key={level} value={level}>
                                    {level}
                                </option>
                            ))}
                        </Select>

                        <DateTimeField
                            date={filterDraft.afterDate}
                            label="Time After"
                            onDate={(afterDate) => setFilterDraft({ ...filterDraft, afterDate })}
                            onTime={(afterTime) => setFilterDraft({ ...filterDraft, afterTime })}
                            time={filterDraft.afterTime}
                        />
                        <DateTimeField
                            date={filterDraft.beforeDate}
                            label="Time Before"
                            onDate={(beforeDate) => setFilterDraft({ ...filterDraft, beforeDate })}
                            onTime={(beforeTime) => setFilterDraft({ ...filterDraft, beforeTime })}
                            time={filterDraft.beforeTime}
                        />

                        <div className="flex justify-end gap-2 border-t border-gray-100 pt-2 dark:border-gray-700">
                            <Button onClick={handleResetFilters} variant="secondary">
                                Reset
                            </Button>
                            <Button type="submit">Apply</Button>
                        </div>
                    </form>
                )}
            </PopoverPanel>
        </Popover>
    )
}
