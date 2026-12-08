import { FC, useState } from 'react'

import { difficulties, getInstrumentPrettyName, slotNames, slotOf, splitSection } from '@utils/names'

// Slots show in this order. Guitar, bass and drums always show (faded when not charted); the rest only
// when charted.
const slotOrder = [
    'guitar',
    'rhythm',
    'bass',
    'drums',
    'keys',
    'guitarcoop',
    'vocals',
    'guitarghl',
    'bassghl',
    'rhythmghl',
    'guitarcoopghl',
]
const alwaysShown = new Set(['guitar', 'bass', 'drums'])

const Slot: FC<{ charted?: string[]; generated?: Set<string>; name: string; slot?: string }> = ({
    charted,
    generated,
    name,
    slot,
}) => {
    // Offline, or for an instrument Encore has no icon for, the slot shows the name's first letter.
    const [iconFailed, setIconFailed] = useState(false)
    const label = charted
        ? `${name}: ${charted.map((d) => (generated?.has(d) ? `${d} (generated)` : d)).join(', ')}`
        : `${name}: not charted`
    const dotColor = (d: string) => {
        if (!charted?.includes(d)) return 'bg-gray-300 dark:bg-gray-600'
        return generated?.has(d) ? 'bg-green-500' : 'bg-sky-500'
    }

    return (
        <span
            aria-label={label}
            className={`flex flex-col items-center gap-0.5 ${charted ? '' : 'opacity-25'}`}
            role="img"
            title={label}
        >
            {slot && !iconFailed ? (
                <img
                    alt=""
                    className="h-5 w-5"
                    onError={() => setIconFailed(true)}
                    src={`https://static.enchor.us/instrument-${slot}.png`}
                />
            ) : (
                <span className="flex h-5 w-5 items-center justify-center rounded-full border border-gray-400 text-[10px] font-bold text-gray-600 dark:text-gray-300">
                    {name[0]}
                </span>
            )}
            <span className="flex gap-px">
                {difficulties.map((d) => (
                    <span className={`h-1 w-1 rounded-full ${dotColor(d)}`} key={d} />
                ))}
            </span>
        </span>
    )
}

// InstrumentIcons shows a chart's instruments as game icons in a fixed order, each with its charted
// difficulties (Easy to Expert) as dots underneath: green where CMM generated the difficulty (generated
// lists those chart sections, such as "HardSingle"), blue where it was charted.
export const InstrumentIcons: FC<{ generated?: string[]; instruments: Record<string, string[]> }> = ({
    generated = [],
    instruments,
}) => {
    const bySlot = new Map<string, string[]>()
    const unknown: [string, string[]][] = []
    const generatedBy = new Map<string, Set<string>>()

    for (const section of generated) {
        const parts = splitSection(section)
        if (!parts) continue
        const key = slotOf[parts.instrument.toLowerCase()] ?? parts.instrument
        generatedBy.set(key, (generatedBy.get(key) ?? new Set()).add(parts.difficulty))
    }

    for (const [instrument, diffs] of Object.entries(instruments)) {
        const slot = slotOf[instrument.toLowerCase()]
        if (slot) bySlot.set(slot, [...new Set([...(bySlot.get(slot) ?? []), ...diffs])])
        else unknown.push([instrument, diffs])
    }

    return (
        <span className="flex flex-wrap items-start gap-1.5">
            {slotOrder
                .filter((slot) => alwaysShown.has(slot) || bySlot.has(slot))
                .map((slot) => (
                    <Slot
                        charted={bySlot.get(slot)}
                        generated={generatedBy.get(slot)}
                        key={slot}
                        name={slotNames[slot]}
                        slot={slot}
                    />
                ))}
            {unknown.map(([instrument, diffs]) => (
                <Slot
                    charted={diffs}
                    generated={generatedBy.get(instrument)}
                    key={instrument}
                    name={getInstrumentPrettyName(instrument)}
                />
            ))}
        </span>
    )
}
