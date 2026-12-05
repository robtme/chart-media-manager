import { FC } from 'react'

import { LibraryChoice } from '@utils/use-library-choice'

import { Select } from './select'

type SelectProps = Omit<Parameters<typeof Select>[0], 'children' | 'onChange' | 'value'>

type LibrarySelectProps = {
    choice: LibraryChoice
    // emptyLabel is shown when there's no library to choose.
    emptyLabel?: string
} & SelectProps

// LibrarySelect picks a library for a useLibraryChoice.
export const LibrarySelect: FC<LibrarySelectProps> = ({ choice, emptyLabel = 'No libraries yet', ...props }) => (
    <Select {...props} onChange={(e) => choice.setValue(e.target.value)} value={choice.value}>
        {choice.options.length === 0 && <option value="">{emptyLabel}</option>}
        {choice.options.map((option) => (
            <option key={option.value} value={option.value}>
                {option.label}
            </option>
        ))}
    </Select>
)
