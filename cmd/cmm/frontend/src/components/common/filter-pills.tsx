import { Menu, MenuButton, MenuItem, MenuItems } from '@headlessui/react'
import { PlusIcon, XMarkIcon } from '@heroicons/react/24/outline'
import { ReactNode, useEffect, useRef, useState } from 'react'

export type FilterField<K extends string> = {
    key: K
    label: string
    // onPick replaces typing: the pill opens a picker (e.g. a modal) and shows what was picked.
    onPick?: () => void
    // options turns the filter into a dropdown; the rest are typed in.
    options?: string[][]
}

type FilterPillsProps<K extends string> = {
    className?: string
    // emptyHint shows while no filter is in use.
    emptyHint: string
    fields: FilterField<K>[]
    // max caps how many filters can be in use at once.
    max?: number
    onChange: (key: K, value: string) => void
    onClear: () => void
    // trailing sits at the bar's far end, after Clear.
    trailing?: ReactNode
    values: Partial<Record<K, string>>
}

const controlClass =
    'h-full border-0 bg-transparent py-0 pl-1 text-sm font-medium text-sky-900 placeholder:font-normal placeholder:text-sky-700/50 focus:outline-hidden focus:ring-0 dark:text-sky-100 dark:placeholder:text-sky-300/40'

const placeholderClass = 'font-normal text-sky-700/50 dark:text-sky-300/40'

// FilterPills starts empty: filters are added from a menu, show as pills while in use, and are removed
// with their ×. A filter set from elsewhere (clicking an artist in a list) shows up on its own.
export const FilterPills = <K extends string>({
    className = '',
    emptyHint,
    fields,
    max = fields.length,
    onChange,
    onClear,
    trailing,
    values,
}: FilterPillsProps<K>) => {
    // added holds filters picked from the menu that have no value yet, so their pill shows while typing.
    const [added, setAdded] = useState<K[]>([])
    const [focus, setFocus] = useState<K>()
    const controls = useRef<Partial<Record<K, HTMLElement | null>>>({})

    // A filter added from the menu is ready to type into straight away.
    useEffect(() => {
        if (focus) controls.current[focus]?.focus()
    }, [focus])

    const shown = fields.filter((f) => values[f.key] || added.includes(f.key))
    const available = shown.length < max ? fields.filter((f) => !shown.includes(f)) : []

    const add = (field: FilterField<K>) => {
        setAdded((prev) => [...prev, field.key])
        if (field.onPick) field.onPick()
        else setFocus(field.key)
    }

    const remove = (key: K) => {
        setAdded((prev) => prev.filter((k) => k !== key))
        setFocus(undefined)
        onChange(key, '')
    }

    return (
        <div className={`flex flex-wrap items-center gap-2 ${className}`}>
            {shown.map(({ key, label, onPick, options }) => (
                <span
                    className="flex h-7 items-center rounded-full bg-sky-50 pl-3 pr-1 text-sm ring-1 ring-inset ring-sky-200 dark:bg-sky-900/30 dark:ring-sky-800"
                    key={key}
                >
                    <span className="text-sky-700/70 dark:text-sky-300/70">{label}:</span>
                    {onPick ? (
                        <button className={`${controlClass} pr-1`} onClick={onPick} type="button">
                            {values[key] || <span className={placeholderClass}>pick one</span>}
                        </button>
                    ) : options ? (
                        <select
                            aria-label={label}
                            className={`${controlClass} pr-7`}
                            onChange={(e) => onChange(key, e.target.value)}
                            ref={(el) => {
                                controls.current[key] = el
                            }}
                            value={values[key] ?? ''}
                        >
                            <option value="">any</option>
                            {options.map(([value, text]) => (
                                <option key={value} value={value}>
                                    {text}
                                </option>
                            ))}
                        </select>
                    ) : (
                        // The input sizes to its text: an invisible copy in the same grid cell sets the width, so a
                        // short value doesn't leave a gap before the ×. size={1} drops the input's own default width.
                        <span className="inline-grid">
                            <span
                                aria-hidden="true"
                                className="invisible col-start-1 row-start-1 whitespace-pre pl-1 pr-1 text-sm font-medium"
                            >
                                {values[key] || 'type to filter'}
                            </span>
                            <input
                                aria-label={label}
                                className={`${controlClass} col-start-1 row-start-1 w-full min-w-[2ch] pr-1`}
                                onChange={(e) => onChange(key, e.target.value)}
                                placeholder="type to filter"
                                ref={(el) => {
                                    controls.current[key] = el
                                }}
                                size={1}
                                type="text"
                                value={values[key] ?? ''}
                            />
                        </span>
                    )}
                    <button
                        aria-label={`Remove ${label} filter`}
                        className="rounded-full p-1 text-sky-500 transition-colors hover:bg-sky-100 hover:text-sky-700 dark:text-sky-400 dark:hover:bg-sky-800/50 dark:hover:text-sky-200"
                        onClick={() => remove(key)}
                        type="button"
                    >
                        <XMarkIcon aria-hidden="true" className="h-3.5 w-3.5" />
                    </button>
                </span>
            ))}

            {available.length > 0 && (
                <Menu as="div" className="relative">
                    <MenuButton className="flex h-7 items-center gap-1 rounded-full border border-dashed border-gray-300 px-2.5 text-sm font-medium text-gray-500 transition-colors hover:bg-gray-50 hover:text-gray-700 focus:outline-hidden data-focus:ring-2 data-focus:ring-sky-500 dark:border-gray-600 dark:text-gray-400 dark:hover:bg-gray-700/50 dark:hover:text-gray-200">
                        <PlusIcon aria-hidden="true" className="h-4 w-4" />
                        Add filter
                    </MenuButton>
                    <MenuItems
                        className="absolute left-0 z-20 mt-1 w-44 origin-top-left overflow-hidden rounded-lg border bg-white shadow-lg transition data-closed:scale-95 data-closed:opacity-0 focus:outline-hidden dark:border-gray-700 dark:bg-gray-800"
                        transition
                    >
                        {available.map((field) => (
                            <MenuItem key={field.key}>
                                <button
                                    className="block w-full px-3 py-1.5 text-left text-sm text-gray-700 data-focus:bg-sky-50 dark:text-gray-300 dark:data-focus:bg-sky-900/30"
                                    onClick={() => add(field)}
                                    type="button"
                                >
                                    {field.label}
                                </button>
                            </MenuItem>
                        ))}
                    </MenuItems>
                </Menu>
            )}

            {shown.length === 0 && <span className="text-sm text-gray-400 dark:text-gray-500">{emptyHint}</span>}

            <div className="ml-auto flex items-center gap-4 text-sm font-medium">
                {shown.length > 0 && (
                    <button
                        className="text-gray-500 transition-colors hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200"
                        onClick={() => {
                            setAdded([])
                            onClear()
                        }}
                        type="button"
                    >
                        Clear
                    </button>
                )}
                {trailing}
            </div>
        </div>
    )
}
