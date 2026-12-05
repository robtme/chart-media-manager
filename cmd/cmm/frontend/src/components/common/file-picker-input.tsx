import { FolderOpenIcon } from '@heroicons/react/24/outline'
import { Dialogs } from '@wailsio/runtime'
import { FC } from 'react'

import { Input } from './input'

type FilePickerInputProps = {
    dialogTitle?: string
    label?: string
    onChange: (value: string) => void
    placeholder?: string
    value: string
}

export const FilePickerInput: FC<FilePickerInputProps> = ({
    dialogTitle = 'Select Directory',
    label,
    onChange,
    placeholder = '/path/to/directory',
    value,
}) => {
    const handleBrowse = async () => {
        const res = await Dialogs.OpenFile({
            CanChooseDirectories: true,
            CanChooseFiles: false,
            CanCreateDirectories: true,
            Title: dialogTitle,
        })
        if (res) {
            onChange(res)
        }
    }

    return (
        <Input
            label={label}
            onChange={(e) => onChange(e.target.value)}
            placeholder={placeholder}
            trailing={
                <button
                    aria-label={dialogTitle}
                    className="flex h-9 items-center rounded-r-lg border border-l-0 border-gray-300 bg-gray-50 px-3 text-gray-500 transition-colors hover:text-sky-500 dark:border-gray-600 dark:bg-gray-800"
                    onClick={() => void handleBrowse()}
                    title={dialogTitle}
                    type="button"
                >
                    <FolderOpenIcon aria-hidden="true" className="h-5 w-5" />
                </button>
            }
            value={value}
        />
    )
}
