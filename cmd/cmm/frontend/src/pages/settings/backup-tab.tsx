import { ArrowDownTrayIcon, ArrowPathIcon, ArrowUpTrayIcon, ExclamationTriangleIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'
import { useNavigate } from 'react-router-dom'

import { Button } from '@components/common/button'
import { useAppContext } from '@context/app/context'
import { confirm } from '@utils/confirm'
import { useRun } from '@utils/use-run'
import { useToast } from '@utils/use-toast'
import { ExportSettings, ImportSettings, ResetDatabase, ResetSettings } from '@wails/cmd/cmm/app'

import { Group, Row } from './rows'

export const BackupTab: FC<{ reload: <T>(action: () => Promise<T>) => Promise<T> }> = ({ reload }) => {
    const run = useRun()
    const toast = useToast()
    const navigate = useNavigate()
    const { refreshServers } = useAppContext()

    const handleResetDatabase = async () => {
        const question =
            'Are you absolutely sure you want to reset the database? This will remove all indexed libraries, songs and settings. Your library files will NOT be deleted, but the archived songs kept outside them are.'
        if (!(await confirm('Reset Database', question, 'warning'))) return

        if (
            await run(() => reload(ResetDatabase), {
                failure: 'Failed to reset the database',
                success: 'Database reset complete',
            })
        ) {
            // Every library and server is gone, so the app's lists are refreshed and the dashboard shown
            // empty, rather than reloading the page.
            await refreshServers()
            void navigate('/')
        }
    }

    // pick runs a file dialog action, toasting only when the user chose a file.
    const pick = (action: () => Promise<string>, failure: string, success: string) =>
        run(
            async () => {
                if (await action()) toast.success(success)
            },
            { failure }
        )

    const handleResetSettings = async () => {
        const question = 'Are you sure you want to reset all settings to their default values? This cannot be undone.'
        if (!(await confirm('Reset Settings', question, 'warning'))) return

        await run(() => reload(ResetSettings), {
            failure: 'Failed to reset settings',
            success: 'Settings reset to defaults',
        })
    }

    return (
        <>
            <Group title="Backup">
                <Row description="Save every setting to a JSON file." label="Export settings">
                    {(id) => (
                        <Button
                            icon={<ArrowUpTrayIcon aria-hidden="true" className="h-4 w-4" />}
                            id={id}
                            onClick={() => void pick(ExportSettings, 'Failed to export settings', 'Settings exported')}
                            variant="secondary"
                        >
                            Export
                        </Button>
                    )}
                </Row>
                <Row
                    description="Load settings from an export. Anything the file leaves out is kept."
                    label="Import settings"
                >
                    {(id) => (
                        <Button
                            icon={<ArrowDownTrayIcon aria-hidden="true" className="h-4 w-4" />}
                            id={id}
                            onClick={() =>
                                void pick(
                                    () => reload(ImportSettings),
                                    'Failed to import settings',
                                    'Settings imported'
                                )
                            }
                            variant="secondary"
                        >
                            Import
                        </Button>
                    )}
                </Row>
            </Group>

            <Group title="Reset">
                <Row
                    description="Put every setting back to its default. Libraries and songs are untouched."
                    label="Reset settings"
                >
                    {(id) => (
                        <Button
                            icon={<ArrowPathIcon aria-hidden="true" className="h-4 w-4" />}
                            id={id}
                            onClick={() => void handleResetSettings()}
                            variant="secondary"
                        >
                            Reset settings
                        </Button>
                    )}
                </Row>
                <Row
                    description="Forget every library, indexed song and setting. Song files on disk are not deleted."
                    label="Reset database"
                >
                    {(id) => (
                        <Button
                            icon={<ExclamationTriangleIcon aria-hidden="true" className="h-4 w-4" />}
                            id={id}
                            onClick={() => void handleResetDatabase()}
                            variant="danger"
                        >
                            Reset database
                        </Button>
                    )}
                </Row>
            </Group>
        </>
    )
}
