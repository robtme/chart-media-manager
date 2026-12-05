import { FC, useId } from 'react'

type CheckboxFieldProps = {
    checked: boolean
    description?: string
    label: string
    onChange: (checked: boolean) => void
}

export const CheckboxField: FC<CheckboxFieldProps> = ({ checked, description, label, onChange }) => {
    const id = useId()

    return (
        <div className="flex items-start">
            <div className="flex h-6 items-center">
                <input
                    checked={checked}
                    className="h-4 w-4 rounded-sm border-gray-300 text-sky-600 focus:ring-sky-500 dark:border-gray-600 dark:bg-gray-700"
                    id={id}
                    onChange={(e) => onChange(e.target.checked)}
                    type="checkbox"
                />
            </div>
            <div className="ml-3 text-sm leading-6">
                <label className="font-medium text-gray-900 dark:text-gray-100" htmlFor={id}>
                    {label}
                </label>
                {description && <p className="text-gray-500 dark:text-gray-400">{description}</p>}
            </div>
        </div>
    )
}
