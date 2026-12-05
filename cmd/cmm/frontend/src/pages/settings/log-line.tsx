import { Disclosure, DisclosureButton, DisclosurePanel } from '@headlessui/react'
import { ComponentProps, FC, Fragment } from 'react'

import { Badge } from '@components/common/badge'
import { collapsePanel } from '@utils/transitions'
import * as model from '@wails/pkg/model/models'

const levelVariants: Record<string, ComponentProps<typeof Badge>['variant']> = {
    error: 'red',
    fatal: 'red',
    info: 'sky',
    panic: 'red',
    warn: 'amber',
}

const timeFormat: Intl.DateTimeFormatOptions = { hour: '2-digit', minute: '2-digit', second: '2-digit' }

export const LogLine: FC<{ date: Date; log: model.Log }> = ({ date, log }) => {
    const fields = Object.entries(log.fields ?? {})

    return (
        <Disclosure>
            <DisclosureButton className="grid w-full grid-cols-[6.5rem_3.75rem_minmax(0,1fr)] items-center gap-3 px-4 py-1.5 text-left transition-colors hover:bg-gray-50 focus:outline-hidden data-open:bg-sky-50/60 data-focus:bg-sky-50 dark:hover:bg-gray-700/40 dark:data-open:bg-sky-900/20 dark:data-focus:bg-sky-900/30">
                <time className="font-mono text-xs text-gray-500 dark:text-gray-400" dateTime={date.toISOString()}>
                    {date.toLocaleTimeString(undefined, timeFormat)}
                </time>
                <span>
                    <Badge variant={levelVariants[log.level]}>{log.level}</Badge>
                </span>
                <span className="flex min-w-0 items-baseline gap-3">
                    <span className="max-w-full shrink-0 truncate text-sm text-gray-900 dark:text-gray-100">
                        {log.message}
                    </span>
                    {log.error && (
                        <span className="min-w-0 truncate font-mono text-xs text-red-600 dark:text-red-400">
                            {log.error}
                        </span>
                    )}
                    {fields.length > 0 && (
                        <span className="min-w-0 truncate font-mono text-xs text-gray-400 dark:text-gray-500">
                            {fields.map(([key, value]) => `${key}=${value}`).join('  ')}
                        </span>
                    )}
                </span>
            </DisclosureButton>
            <DisclosurePanel className={collapsePanel} transition>
                <div className="overflow-hidden">
                    {/* body disables selection app-wide; log details are worth copying. */}
                    <dl className="mx-4 mb-2 mt-1 grid select-text grid-cols-[max-content_minmax(0,1fr)] gap-x-4 gap-y-1 rounded-lg border border-gray-200 bg-gray-50 p-3 font-mono text-xs dark:border-gray-700 dark:bg-gray-900/60">
                        <dt className="text-gray-500 dark:text-gray-400">time</dt>
                        <dd className="text-gray-700 dark:text-gray-300">{date.toLocaleString()}</dd>
                        <dt className="text-gray-500 dark:text-gray-400">message</dt>
                        <dd className="whitespace-pre-wrap wrap-break-word text-gray-900 dark:text-gray-100">
                            {log.message}
                        </dd>
                        {log.error && (
                            <>
                                <dt className="text-gray-500 dark:text-gray-400">error</dt>
                                <dd className="whitespace-pre-wrap wrap-break-word text-red-600 dark:text-red-400">
                                    {log.error}
                                </dd>
                            </>
                        )}
                        {fields.map(([key, value]) => (
                            <Fragment key={key}>
                                <dt className="text-gray-500 dark:text-gray-400">{key}</dt>
                                <dd className="whitespace-pre-wrap break-all text-gray-700 dark:text-gray-300">
                                    {value}
                                </dd>
                            </Fragment>
                        ))}
                    </dl>
                </div>
            </DisclosurePanel>
        </Disclosure>
    )
}
