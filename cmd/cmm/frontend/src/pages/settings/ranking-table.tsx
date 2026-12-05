import { PlusIcon, TrashIcon } from '@heroicons/react/24/outline'
import { FC, FormEvent, useId, useState } from 'react'

import { Button } from '@components/common/button'
import { IconButton, iconButtonRed } from '@components/common/icon-button'
import { Input } from '@components/common/input'
import { NumberInput } from '@components/forms/number-input'

import { Group } from './rows'

type RankingTableProps = {
    description: string
    entries: Record<string, number>
    keyLabel: string
    keyPlaceholder: string
    // labelFor shows a friendly name above the raw key.
    labelFor?: (key: string) => string
    onChange: (entries: Record<string, number>) => void
    // suggestions are offered while typing a new key.
    suggestions?: string[]
    title: string
}

export const RankingTable: FC<RankingTableProps> = ({
    description,
    entries,
    keyLabel,
    keyPlaceholder,
    labelFor,
    onChange,
    suggestions,
    title,
}) => {
    const listID = useId()
    const [newKey, setNewKey] = useState('')
    const [newRank, setNewRank] = useState(0)

    const handleAdd = (e: FormEvent) => {
        e.preventDefault()
        if (!newKey.trim()) return
        onChange({ ...entries, [newKey.trim().toLowerCase()]: newRank })
        setNewKey('')
        setNewRank(0)
    }

    const handleRemove = (key: string) => {
        const { [key]: _removed, ...rest } = entries
        onChange(rest)
    }

    const sorted = Object.entries(entries).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))

    return (
        <Group description={description} title={title}>
            <div className="max-h-80 overflow-y-auto">
                <table className="min-w-full">
                    <thead className="sticky top-0 z-10 bg-gray-50 dark:bg-gray-800">
                        <tr>
                            <th className="label-caps py-2 pl-4 pr-3 text-left" scope="col">
                                {keyLabel}
                            </th>
                            <th className="label-caps px-3 py-2 text-left" scope="col">
                                Priority
                            </th>
                            <th className="py-2 pl-3 pr-4" scope="col">
                                <span className="sr-only">Remove</span>
                            </th>
                        </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100 dark:divide-gray-700/60">
                        {sorted.map(([key, rank]) => (
                            <tr className="hover:bg-gray-50 dark:hover:bg-gray-700/40" key={key}>
                                <td className="py-1.5 pl-4 pr-3 text-sm">
                                    {labelFor ? (
                                        <>
                                            <div className="font-medium text-gray-900 dark:text-gray-100">
                                                {labelFor(key)}
                                            </div>
                                            <div className="font-mono text-xs text-gray-500 dark:text-gray-400">
                                                {key}
                                            </div>
                                        </>
                                    ) : (
                                        <span className="font-medium text-gray-900 dark:text-gray-100">{key}</span>
                                    )}
                                </td>
                                <td className="px-3 py-1.5">
                                    <NumberInput
                                        aria-label={`Priority for ${key}`}
                                        className="w-20"
                                        onValue={(v) => onChange({ ...entries, [key]: v })}
                                        size="sm"
                                        value={rank}
                                    />
                                </td>
                                <td className="py-1.5 pl-3 pr-4 text-right">
                                    <IconButton
                                        className={iconButtonRed}
                                        icon={TrashIcon}
                                        label={`Remove ${key}`}
                                        onClick={() => handleRemove(key)}
                                    />
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {sorted.length === 0 && (
                    <p className="px-4 py-6 text-center text-sm text-gray-500 dark:text-gray-400">No rankings yet.</p>
                )}
            </div>

            <form className="flex items-end gap-2 bg-gray-50 px-4 py-3 dark:bg-gray-800/60" onSubmit={handleAdd}>
                <Input
                    className="flex-1"
                    label={`New ${keyLabel.toLowerCase()}`}
                    list={suggestions && listID}
                    onChange={(e) => setNewKey(e.target.value)}
                    placeholder={keyPlaceholder}
                    value={newKey}
                />
                <NumberInput className="w-24" label="Priority" onValue={setNewRank} value={newRank} />
                <Button
                    disabled={!newKey.trim()}
                    icon={<PlusIcon aria-hidden="true" className="h-4 w-4" />}
                    type="submit"
                >
                    Add
                </Button>
                {suggestions && (
                    <datalist id={listID}>
                        {suggestions
                            .filter((s) => !(s in entries))
                            .map((s) => (
                                <option key={s} value={s}>
                                    {labelFor?.(s)}
                                </option>
                            ))}
                    </datalist>
                )}
            </form>
        </Group>
    )
}
