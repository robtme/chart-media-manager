import { Switch } from '@headlessui/react'
import { FC, ReactNode, useId } from 'react'

import * as model from '@wails/pkg/model/models'

export type SettingsPatch = (patch: Partial<model.Settings>) => void

// Group is a titled card of setting rows, separated by dividers.
export const Group: FC<{ children: ReactNode; description?: ReactNode; title: string }> = ({
    children,
    description,
    title,
}) => (
    <section>
        <h3 className="text-sm font-semibold text-gray-900 dark:text-gray-100">{title}</h3>
        {description && <p className="mt-1 text-sm text-gray-500 dark:text-gray-400">{description}</p>}
        <div className="mt-3 divide-y divide-gray-200 overflow-hidden rounded-xl border border-gray-200 bg-white dark:divide-gray-700 dark:border-gray-700 dark:bg-gray-800">
            {children}
        </div>
    </section>
)

type RowProps = {
    // children is the control, given the row's id so its label can point at it.
    children: (id: string) => ReactNode
    description?: ReactNode
    label: string
    // stacked puts a wide control (a path, a pattern) under the label instead of beside it.
    stacked?: boolean
}

// Row is one setting: label and description on the left, its control on the right.
export const Row: FC<RowProps> = ({ children, description, label, stacked }) => {
    const id = useId()

    return (
        <div className={`gap-x-6 gap-y-3 px-4 py-3.5 ${stacked ? '' : 'flex flex-col sm:flex-row sm:items-center'}`}>
            <div className="min-w-0 flex-1">
                <label className="text-sm font-medium text-gray-900 dark:text-gray-100" htmlFor={id} id={`${id}-label`}>
                    {label}
                </label>
                {description && <p className="mt-0.5 text-sm text-gray-500 dark:text-gray-400">{description}</p>}
            </div>
            <div className={stacked ? 'mt-3' : 'shrink-0'}>{children(id)}</div>
        </div>
    )
}

export const Toggle: FC<{ checked: boolean; id: string; onChange: (checked: boolean) => void }> = ({
    checked,
    id,
    onChange,
}) => (
    <Switch
        checked={checked}
        className="group relative inline-flex h-6 w-11 shrink-0 cursor-pointer rounded-full border-2 border-transparent bg-gray-200 transition-colors focus:outline-hidden focus-visible:ring-2 focus-visible:ring-sky-500 focus-visible:ring-offset-2 data-checked:bg-sky-600 dark:bg-gray-700 dark:focus-visible:ring-offset-gray-800 dark:data-checked:bg-sky-500"
        id={id}
        onChange={onChange}
    >
        <span className="pointer-events-none inline-block h-5 w-5 translate-x-0 rounded-full bg-white shadow-sm ring-0 transition-transform group-data-checked:translate-x-5" />
    </Switch>
)

// Segmented is a small set of mutually exclusive options, shown as one joined control.
export const Segmented: FC<{
    id: string
    onChange: (value: string) => void
    options: { label: string; value: string }[]
    value: string
}> = ({ id, onChange, options, value }) => (
    // A label can't point at a radiogroup, so the group names itself from the row's label.
    <div
        aria-labelledby={`${id}-label`}
        className="inline-flex rounded-lg bg-gray-100 p-0.5 dark:bg-gray-700"
        role="radiogroup"
    >
        {options.map((option) => (
            <button
                aria-checked={option.value === value}
                className={`rounded-md px-3 py-1 text-sm font-medium transition-colors focus:outline-hidden focus-visible:ring-2 focus-visible:ring-sky-500 ${
                    option.value === value
                        ? 'bg-white text-gray-900 shadow-xs dark:bg-gray-900 dark:text-gray-100'
                        : 'text-gray-500 hover:text-gray-700 dark:text-gray-400 dark:hover:text-gray-200'
                }`}
                key={option.value}
                onClick={() => onChange(option.value)}
                role="radio"
                type="button"
            >
                {option.label}
            </button>
        ))}
    </div>
)
