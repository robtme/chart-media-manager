import { Disclosure, DisclosureButton, DisclosurePanel } from '@headlessui/react'
import { CheckIcon, ChevronRightIcon } from '@heroicons/react/24/outline'
import { FC } from 'react'

import { Input } from '@components/common/input'
import { difficulties, getInstrumentPrettyName } from '@utils/names'
import { toInt } from '@utils/numbers'
import { collapsePanel } from '@utils/transitions'
import * as model from '@wails/pkg/model/models'

import { BlocklistGroup } from './blocklist-group'
import { Group, Row, SettingsPatch, Toggle } from './rows'

const mainInstruments = ['Single', 'Bass', 'Rhythm', 'Drums', 'Keyboard']
const extraInstruments = ['DoubleGuitar', 'DoubleBass', 'DoubleRhythm', 'GHLGuitar', 'GHLBass', 'GHLCoop', 'GHLRhythm']

// getInstrumentPrettyName folds co-op bass and rhythm into their base instrument; the matrix lists both.
const instrumentLabels: Record<string, string> = {
    DoubleBass: 'Co-op Bass',
    DoubleRhythm: 'Co-op Rhythm',
}

const codecs = [
    { key: 'vorbis', label: 'OGG Vorbis' },
    { key: 'opus', label: 'Opus' },
    { key: 'mp3', label: 'MP3' },
    { key: 'wav', label: 'WAV' },
]

// Narrow windows get thinner difficulty columns, so instrument names keep their room.
const grid =
    'grid grid-cols-[minmax(4.5rem,1fr)_repeat(4,minmax(0,3rem))] items-center gap-x-1 sm:grid-cols-[minmax(0,1fr)_repeat(4,5rem)]'

const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase()

const label = (instrument: string) => instrumentLabels[instrument] ?? getInstrumentPrettyName(instrument)

// summarize turns the requirements into a sentence, e.g. "Songs need Guitar (Expert) and Drums (Hard, Expert)."
const summarize = (reqs: model.InstrumentRequirement[]) => {
    if (reqs.length === 0) return 'Nothing is required, so every song passes.'

    const byInstrument = new Map<string, string[]>()
    for (const req of reqs) {
        const name = label(req.instrument)
        byInstrument.set(name, [...(byInstrument.get(name) ?? []), req.minDifficulty])
    }

    const parts = [...byInstrument].map(([name, diffs]) => `${name} (${diffs.join(', ')})`)
    return `Songs need ${parts.length > 1 ? `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}` : parts[0]}.`
}

const RequirementRows: FC<{
    has: (instrument: string, difficulty: string) => boolean
    instruments: string[]
    onToggle: (instrument: string, difficulty: string) => void
}> = ({ has, instruments, onToggle }) =>
    instruments.map((instrument) => (
        <div className={`${grid} py-1`} key={instrument}>
            <span className="truncate text-sm text-gray-900 dark:text-gray-100">{label(instrument)}</span>
            {difficulties.map((difficulty) => {
                const on = has(instrument, difficulty)
                return (
                    <button
                        aria-label={`Require ${difficulty} ${label(instrument)}`}
                        aria-pressed={on}
                        className={`mx-auto flex h-7 w-full items-center justify-center rounded-md border transition-colors focus:outline-hidden focus-visible:ring-2 focus-visible:ring-sky-500 ${
                            on
                                ? 'border-sky-600 bg-sky-600 text-white hover:bg-sky-700'
                                : 'border-gray-200 text-gray-300 hover:border-sky-300 hover:bg-sky-50 dark:border-gray-600 dark:text-gray-600 dark:hover:border-sky-500 dark:hover:bg-sky-900/20'
                        }`}
                        key={difficulty}
                        onClick={() => onToggle(instrument, difficulty)}
                        type="button"
                    >
                        {on ? (
                            <CheckIcon aria-hidden="true" className="h-4 w-4" />
                        ) : (
                            <span aria-hidden="true">&middot;</span>
                        )}
                    </button>
                )
            })}
        </div>
    ))

export const CleanupTab: FC<{ settings: model.Settings; update: SettingsPatch }> = ({ settings, update }) => {
    const reqs = settings.minRequirements
    const ignored = settings.identicalNotesIgnored

    const has = (instrument: string, difficulty: string) =>
        reqs.some((r) => same(r.instrument, instrument) && same(r.minDifficulty, difficulty))

    const handleToggle = (instrument: string, difficulty: string) =>
        update({
            minRequirements: has(instrument, difficulty)
                ? reqs.filter((r) => !(same(r.instrument, instrument) && same(r.minDifficulty, difficulty)))
                : [...reqs, new model.InstrumentRequirement({ instrument, minDifficulty: difficulty })],
        })

    // An imported requirement may name an instrument the matrix doesn't list; it still gets a row.
    const known = [...mainInstruments, ...extraInstruments]
    const unknown = [...new Set(reqs.map((r) => r.instrument))].filter((i) => !known.some((k) => same(k, i)))
    const extras = [...extraInstruments, ...unknown]
    // Only read on mount: unticking the last one mustn't collapse the section under the cursor.
    const extrasRequired = reqs.some((r) => extras.some((e) => same(e, r.instrument)))

    return (
        <>
            <section>
                <h3 className="text-sm font-semibold text-gray-900 dark:text-gray-100">Cleanup rules</h3>
                <p className="mt-1 text-sm text-gray-500 dark:text-gray-400">
                    What a cleanup archives and tidies. Cleaning up a server library uses your required difficulties,
                    bitrates and rankings; its extra files and folder layout follow the server's own settings.
                </p>
            </section>
            <Group
                description="Songs missing a selected difficulty are archived on cleanup, skipped when syncing remote libraries, and flagged in Find Charts."
                title="Required difficulties"
            >
                <div className="px-4 py-3">
                    <div className={`${grid} pb-1`}>
                        <span className="label-caps truncate">Instrument</span>
                        {difficulties.map((d) => (
                            <span className="label-caps text-center" key={d} title={d}>
                                <span className="sm:hidden">{d[0]}</span>
                                <span className="hidden sm:inline">{d}</span>
                            </span>
                        ))}
                    </div>
                    <RequirementRows has={has} instruments={mainInstruments} onToggle={handleToggle} />
                    <Disclosure as="div" className="mt-1" defaultOpen={extrasRequired}>
                        <DisclosureButton className="group flex items-center gap-1 rounded-sm py-1 text-sm text-sky-600 hover:text-sky-700 focus:outline-hidden data-focus:ring-2 data-focus:ring-sky-500 dark:text-sky-400">
                            <ChevronRightIcon
                                aria-hidden="true"
                                className="h-4 w-4 transition-transform duration-200 group-data-open:rotate-90 motion-reduce:transition-none"
                            />
                            Co-op and GHL instruments
                        </DisclosureButton>
                        <DisclosurePanel className={collapsePanel} transition>
                            {/* The padding keeps focus rings on the edge buttons from being clipped. */}
                            <div className="-mx-1 overflow-hidden px-1">
                                <RequirementRows has={has} instruments={extras} onToggle={handleToggle} />
                            </div>
                        </DisclosurePanel>
                    </Disclosure>
                    <p aria-live="polite" className="mt-2 text-sm text-gray-500 dark:text-gray-400">
                        {summarize(reqs)}
                    </p>
                </div>
            </Group>

            <Group
                description="Hard, Medium and Easy generated from Expert for guitar, bass and keys parts that lack them (.chart only). They count toward required difficulties, but a hand-charted copy of a song wins over a generated one."
                title="Generated difficulties"
            >
                <Row
                    description="Applies to songs as they're added. Use the library menu to generate for songs already there, or to remove generated ones."
                    label="Generate missing difficulties"
                >
                    {(id) => (
                        <Toggle
                            checked={settings.generateDifficulties}
                            id={id}
                            onChange={(generateDifficulties) => update({ generateDifficulties })}
                        />
                    )}
                </Row>
            </Group>

            <Group
                description="Songs with more than two difficulties of an instrument sharing identical notes are archived as invalid and blocklisted. Ignore the check for instruments you don't play."
                title="Identical difficulties"
            >
                {mainInstruments.map((instrument) => (
                    <Row key={instrument} label={`Ignore ${label(instrument)}`}>
                        {(id) => (
                            <Toggle
                                checked={ignored.some((i) => same(i, instrument))}
                                id={id}
                                onChange={(on) =>
                                    update({
                                        identicalNotesIgnored: on
                                            ? [...ignored, instrument]
                                            : ignored.filter((i) => !same(i, instrument)),
                                    })
                                }
                            />
                        )}
                    </Row>
                ))}
            </Group>

            <Group
                description="Songs whose best audio stem falls below its codec's minimum are archived on cleanup as low quality. Leave a codec empty to skip it."
                title="Minimum audio bitrate"
            >
                <div className="grid grid-cols-2 gap-4 px-4 py-3.5 md:grid-cols-4">
                    {codecs.map((codec) => (
                        <Input
                            key={codec.key}
                            label={codec.label}
                            min={0}
                            onChange={(e) =>
                                update({
                                    minBitrates: {
                                        ...(settings.minBitrates || {}),
                                        [codec.key]: toInt(e.target.value),
                                    },
                                })
                            }
                            placeholder="Off"
                            trailing={<span className="ml-2 text-xs text-gray-400">kbps</span>}
                            type="number"
                            // 0 disables the gate; showing "Off" says so better than a bare 0.
                            value={settings.minBitrates?.[codec.key] || ''}
                        />
                    ))}
                </div>
            </Group>

            <Group
                description="Applied to songs as they're added, and to every song folder when a cleanup runs."
                title="Song files"
            >
                <Row
                    description="Background videos (video.*, and background.* when it's a video rather than an image). These are often the largest files."
                    label="Delete video files"
                >
                    {(id) => (
                        <Toggle
                            checked={settings.deleteVideoFiles}
                            id={id}
                            onChange={(deleteVideoFiles) => update({ deleteVideoFiles })}
                        />
                    )}
                </Row>
                <Row description="Crowd noise stems (crowd.*)." label="Delete crowd audio">
                    {(id) => (
                        <Toggle
                            checked={settings.deleteCrowdFiles}
                            id={id}
                            onChange={(deleteCrowdFiles) => update({ deleteCrowdFiles })}
                        />
                    )}
                </Row>
                <Row
                    description="Album art larger than 1024px, the size official charts use, is resized and recompressed in its own format."
                    label="Resize album art"
                >
                    {(id) => (
                        <Toggle
                            checked={settings.shrinkAlbumArt}
                            id={id}
                            onChange={(shrinkAlbumArt) => update({ shrinkAlbumArt })}
                        />
                    )}
                </Row>
            </Group>

            <BlocklistGroup />
        </>
    )
}
