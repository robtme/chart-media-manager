import { FC, useEffect, useState } from 'react'

import { Input } from '@components/common/input'
import { useLatest } from '@utils/use-latest'
import { PreviewFolderName } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { Group, Row, Segmented, SettingsPatch, Toggle } from './rows'

const themes = [
    { label: 'System', value: 'system' },
    { label: 'Light', value: 'light' },
    { label: 'Dark', value: 'dark' },
]

// placeholders are the song fields a folder pattern can use.
const placeholders = ['album', 'artist', 'charter', 'genre', 'icon', 'name', 'year']

export const GeneralTab: FC<{ settings: model.Settings; update: SettingsPatch }> = ({ settings, update }) => {
    const pattern = settings.folderOrganizationPattern
    // Go renders the preview, so it matches what organizing creates; the last one stays up while typing.
    const [preview, setPreview] = useState<string | null>(null)
    const previewCall = useLatest()

    useEffect(() => {
        void previewCall.run(() => PreviewFolderName(pattern), {
            failure: 'Failed to preview the folder',
            onResult: setPreview,
        })
    }, [pattern, previewCall])

    return (
        <>
            <Group title="Appearance">
                <Row label="Theme">
                    {(id) => (
                        <Segmented
                            id={id}
                            onChange={(theme) => update({ theme })}
                            options={themes}
                            value={settings.theme || 'system'}
                        />
                    )}
                </Row>
            </Group>

            <Group
                description="Organizing moves each song into a folder built from its metadata."
                title="Folder organization"
            >
                <Row label="Folder pattern" stacked>
                    {(id) => (
                        <div className="space-y-2">
                            <Input
                                className="font-mono"
                                id={id}
                                onChange={(e) => update({ folderOrganizationPattern: e.target.value })}
                                placeholder="Chart Media Manager/{artist}/{album}/{name}"
                                value={pattern}
                            />
                            <div className="flex flex-wrap gap-1.5">
                                {placeholders.map((key) => (
                                    <button
                                        className="rounded-md border border-gray-200 bg-gray-50 px-2 py-0.5 font-mono text-xs text-gray-600 transition-colors hover:border-sky-300 hover:text-sky-700 dark:border-gray-600 dark:bg-gray-700 dark:text-gray-300 dark:hover:border-sky-500 dark:hover:text-sky-300"
                                        key={key}
                                        onClick={() => update({ folderOrganizationPattern: `${pattern}{${key}}` })}
                                        title={`Append {${key}}`}
                                        type="button"
                                    >
                                        {`{${key}}`}
                                    </button>
                                ))}
                            </div>
                            {preview !== null && (
                                <p className="truncate text-sm text-gray-500 dark:text-gray-400">
                                    Example:{' '}
                                    <span className="font-mono text-gray-700 dark:text-gray-300">
                                        {preview ? `${preview}/` : 'none, songs stay where they are'}
                                    </span>
                                </p>
                            )}
                        </div>
                    )}
                </Row>
                <Row description="Organize the library each time a cleanup finishes." label="Organize after cleanup">
                    {(id) => (
                        <Toggle
                            checked={settings.organizeAutomatically}
                            id={id}
                            onChange={(organizeAutomatically) => update({ organizeAutomatically })}
                        />
                    )}
                </Row>
            </Group>
        </>
    )
}
