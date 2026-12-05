import { ArrowPathIcon, ArrowsRightLeftIcon, ArrowTopRightOnSquareIcon } from '@heroicons/react/24/outline'
import { FC, ReactNode, useEffect, useState } from 'react'

import logo from '@assets/images/symbol.svg'
import { Button } from '@components/common/button'
import { ExternalLink } from '@components/common/external-link'
import { SourceLogo } from '@components/common/source-logo'
import { openExternal } from '@utils/open-external'
import { useLatest } from '@utils/use-latest'
import { useRun } from '@utils/use-run'
import { CheckForUpdates, GetVersion } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

import { Group, Row } from './rows'

const credits: { description: string; icon: ReactNode; name: string; url: string }[] = [
    {
        description: 'The premier search engine for Clone Hero charts.',
        icon: <SourceLogo className="h-5 w-5" decorative source={model.Source.SourceChorus} />,
        name: 'Chorus',
        url: 'https://chorus.fightthe.pw',
    },
    {
        description: "Melody Tolly's toolkit, which converts Rock Band and other game formats into Clone Hero songs.",
        icon: <ArrowsRightLeftIcon aria-hidden="true" className="h-5 w-5 text-sky-600 dark:text-sky-400" />,
        name: 'Onyx',
        url: 'https://github.com/mtolly/onyx',
    },
    {
        description: 'A community-driven platform for rhythm game content.',
        icon: <SourceLogo className="h-5 w-5" decorative source={model.Source.SourceRhythmVerse} />,
        name: 'RhythmVerse',
        url: 'https://rhythmverse.co',
    },
]

export const AboutTab: FC = () => {
    const [version, setVersion] = useState('')
    const run = useRun()
    const versionCall = useLatest()

    useEffect(() => {
        void versionCall.run(GetVersion, { failure: 'Failed to load version', onResult: setVersion })
    }, [versionCall])

    return (
        <section className="space-y-8">
            <div className="flex items-center space-x-4">
                <img alt="" className="h-12 w-12" src={logo} />
                <div>
                    <h3 className="text-xl font-bold text-gray-900 dark:text-gray-100">Chart Media Manager</h3>
                    <p className="text-sm text-gray-500 dark:text-gray-400">
                        {version && `${version} · `}A tool for managing your Clone Hero song library.
                    </p>
                    <p className="text-sm text-gray-500 dark:text-gray-400">
                        Open source on{' '}
                        <ExternalLink href="https://github.com/robtme/chart-media-manager">GitHub</ExternalLink>.
                    </p>
                </div>
            </div>

            <Group title="Updates">
                <Row
                    description={`You're on ${version || 'an unknown version'}. New releases are published on GitHub.`}
                    label="Check for updates"
                >
                    {(id) => (
                        // The update window reports the result, including "up to date".
                        <Button
                            icon={<ArrowPathIcon aria-hidden="true" className="h-4 w-4" />}
                            id={id}
                            onClick={() => void run(CheckForUpdates, { failure: "Couldn't check for updates" })}
                            variant="secondary"
                        >
                            Check now
                        </Button>
                    )}
                </Row>
            </Group>

            <div className="space-y-6">
                <p className="text-sm text-gray-600 dark:text-gray-300">
                    This application would not be possible without the incredible work of the following services and
                    communities:
                </p>

                <div className="grid auto-rows-fr grid-cols-1 gap-4 md:grid-cols-2">
                    {credits.map((credit) => (
                        <button
                            className="group flex flex-col rounded-lg border border-gray-200 bg-white p-4 text-left transition hover:border-sky-400 hover:ring-2 hover:ring-sky-400/30 focus:outline-hidden focus-visible:border-sky-400 focus-visible:ring-2 focus-visible:ring-sky-400/30 dark:border-gray-700 dark:bg-gray-800 dark:hover:border-sky-500 dark:hover:ring-sky-500/30"
                            key={credit.name}
                            onClick={() => void openExternal(credit.url)}
                            title={credit.url}
                            type="button"
                        >
                            <div className="mb-1 flex items-center space-x-2">
                                {credit.icon}
                                <h4 className="flex-1 font-semibold text-gray-900 dark:text-gray-100">{credit.name}</h4>
                                <ArrowTopRightOnSquareIcon
                                    aria-hidden="true"
                                    className="h-4 w-4 text-gray-400 transition-colors group-hover:text-sky-500"
                                />
                            </div>
                            <p className="text-xs text-gray-500 dark:text-gray-400">{credit.description}</p>
                        </button>
                    ))}
                </div>
            </div>
        </section>
    )
}
