import { Tab, TabGroup, TabList, TabPanel, TabPanels } from '@headlessui/react'
import {
    AdjustmentsHorizontalIcon,
    ArchiveBoxIcon,
    ArrowDownTrayIcon,
    Bars3Icon,
    CheckCircleIcon,
    ExclamationCircleIcon,
    InformationCircleIcon,
    SparklesIcon,
    Square2StackIcon,
} from '@heroicons/react/24/outline'
import { ComponentType, FC, useCallback, useEffect, useRef, useState } from 'react'

import { LoadingState } from '@components/common/loading-state'
import { useAppContext } from '@context/app/context'
import { useRun } from '@utils/use-run'
import { GetSettings, UpdateSettings } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { AboutTab } from './about-tab'
import { BackupTab } from './backup-tab'
import { CleanupTab } from './cleanup-tab'
import { DownloadsTab } from './downloads-tab'
import { GeneralTab } from './general-tab'
import { LogsTab } from './logs-tab'
import { RankingsTab } from './rankings-tab'
import { SettingsPatch } from './rows'

// saveDelayMS is how long typing must pause before an edit saves.
const saveDelayMS = 500

const tabs: { icon: ComponentType<{ className?: string }>; name: string }[] = [
    { icon: AdjustmentsHorizontalIcon, name: 'General' },
    { icon: SparklesIcon, name: 'Cleanup' },
    { icon: Square2StackIcon, name: 'Duplicates' },
    { icon: ArrowDownTrayIcon, name: 'Downloads' },
    { icon: Bars3Icon, name: 'Logs' },
    { icon: ArchiveBoxIcon, name: 'Backup & Reset' },
    { icon: InformationCircleIcon, name: 'About' },
]

const tabClass = ({ selected }: { selected: boolean }) =>
    `flex w-full items-center gap-2 whitespace-nowrap rounded-lg px-3 py-2 text-sm font-medium outline-hidden data-focus:ring-2 data-focus:ring-sky-500 ${
        selected
            ? 'bg-sky-50 text-sky-700 dark:bg-sky-500/15 dark:text-sky-300'
            : 'text-gray-600 hover:bg-gray-100 hover:text-gray-900 dark:text-gray-400 dark:hover:bg-gray-800 dark:hover:text-gray-200'
    }`

type SaveState = 'error' | 'idle' | 'saved' | 'saving'

const SaveStatus: FC<{ onRetry: () => void; state: SaveState }> = ({ onRetry, state }) => (
    <p aria-live="polite" className="flex items-center gap-1.5 px-3 text-xs text-gray-500 dark:text-gray-400">
        {state === 'idle' && 'Changes save automatically.'}
        {state === 'saving' && 'Saving...'}
        {state === 'saved' && (
            <>
                <CheckCircleIcon aria-hidden="true" className="h-4 w-4 text-green-600 dark:text-green-400" />
                All changes saved
            </>
        )}
        {state === 'error' && (
            <>
                <ExclamationCircleIcon aria-hidden="true" className="h-4 w-4 text-red-600 dark:text-red-400" />
                Not saved.
                <button
                    className="font-medium text-sky-600 hover:underline dark:text-sky-400"
                    onClick={onRetry}
                    type="button"
                >
                    Retry
                </button>
            </>
        )}
    </p>
)

const Settings: FC = () => {
    const run = useRun()
    const { refreshSettings, settings: saved } = useAppContext()
    // draft is what the page shows. latest mirrors it so a delayed save sends the newest edits.
    const [draft, setDraft] = useState(saved)
    const [saveState, setSaveState] = useState<SaveState>('idle')
    const latest = useRef(draft)
    const timer = useRef<number | undefined>(undefined)

    // A failed first load leaves saved null; opening the page tries again.
    useEffect(() => {
        if (!saved) void refreshSettings()
    }, [refreshSettings, saved])

    // saved is null until the app's first load finishes. Later changes come from this page's own saves,
    // so they're not copied back: doing so would drop anything typed while a save was in flight.
    useEffect(() => {
        if (latest.current || !saved) return
        latest.current = saved
        setDraft(saved)
    }, [saved])

    // Saves run one at a time, each sending the draft as it is when it starts, so an older snapshot can't
    // land after a newer one.
    const saving = useRef(Promise.resolve())

    const save = useCallback(() => {
        window.clearTimeout(timer.current)
        timer.current = undefined

        saving.current = saving.current.then(async () => {
            const settings = latest.current
            if (!settings) return

            setSaveState('saving')
            const ok = await run(
                async () => {
                    await UpdateSettings(settings)
                    await refreshSettings()
                },
                { failure: 'Failed to save settings' }
            )
            setSaveState(ok ? 'saved' : 'error')
        })

        return saving.current
    }, [refreshSettings, run])

    // Leaving the page mid-pause still saves.
    useEffect(
        () => () => {
            if (timer.current) void save()
        },
        [save]
    )

    const update: SettingsPatch = (patch) => {
        if (!latest.current) return
        latest.current = new model.Settings({ ...latest.current, ...patch })
        setDraft(latest.current)
        window.clearTimeout(timer.current)
        timer.current = window.setTimeout(() => void save(), saveDelayMS)
    }

    // reload is for actions that change settings server-side (reset, import): pending edits
    // save first so the action sees them, then the page shows the action's result.
    const reload = async <T,>(action: () => Promise<T>) => {
        if (timer.current) await save()
        const result = await action()
        const fresh = await GetSettings()
        window.clearTimeout(timer.current)
        timer.current = undefined
        latest.current = fresh
        setDraft(fresh)
        await refreshSettings()
        return result
    }

    if (!draft) return <LoadingState message="Loading settings..." />

    return (
        <TabGroup className="flex flex-col gap-6 md:flex-row md:items-start" vertical>
            <div className="shrink-0 space-y-4 md:sticky md:top-6 md:w-52">
                <TabList className="flex gap-1 overflow-x-auto md:flex-col">
                    {tabs.map((tab) => (
                        <Tab className={tabClass} key={tab.name}>
                            <tab.icon aria-hidden="true" className="h-5 w-5 shrink-0" />
                            {tab.name}
                        </Tab>
                    ))}
                </TabList>
                <SaveStatus onRetry={() => void save()} state={saveState} />
            </div>

            {/* Inactive panels unmount, so each panel replays its entrance animation when shown. */}
            <TabPanels className="min-w-0 flex-1 pb-10">
                <TabPanel className="max-w-3xl animate-fade-in-up space-y-8 outline-hidden">
                    <GeneralTab settings={draft} update={update} />
                </TabPanel>
                <TabPanel className="max-w-3xl animate-fade-in-up space-y-8 outline-hidden">
                    <CleanupTab settings={draft} update={update} />
                </TabPanel>
                <TabPanel className="max-w-3xl animate-fade-in-up space-y-8 outline-hidden">
                    <RankingsTab settings={draft} update={update} />
                </TabPanel>
                <TabPanel className="max-w-3xl animate-fade-in-up space-y-8 outline-hidden">
                    <DownloadsTab settings={draft} update={update} />
                </TabPanel>
                {/* Uncapped width: log lines need the room. */}
                <TabPanel className="animate-fade-in-up space-y-8 outline-hidden">
                    <LogsTab settings={draft} update={update} />
                </TabPanel>
                <TabPanel className="max-w-3xl animate-fade-in-up space-y-8 outline-hidden">
                    <BackupTab reload={reload} />
                </TabPanel>
                <TabPanel className="max-w-3xl animate-fade-in-up outline-hidden">
                    <AboutTab />
                </TabPanel>
            </TabPanels>
        </TabGroup>
    )
}

export default Settings
