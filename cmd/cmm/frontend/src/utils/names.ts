// slotOf maps the instrument names charts and sources use to Chorus Encore's icon names. Co-op bass and
// rhythm share their solo part's slot.
export const slotOf: Record<string, string> = {
    bass: 'bass',
    bassghl: 'bassghl',
    coopghl: 'guitarcoopghl',
    doublebass: 'bass',
    doubleguitar: 'guitarcoop',
    doublerhythm: 'rhythm',
    drums: 'drums',
    ghlbass: 'bassghl',
    ghlcoop: 'guitarcoopghl',
    ghlguitar: 'guitarghl',
    ghlrhythm: 'rhythmghl',
    guitar: 'guitar',
    guitarcoop: 'guitarcoop',
    guitarcoopghl: 'guitarcoopghl',
    guitarghl: 'guitarghl',
    keyboard: 'keys',
    keys: 'keys',
    prokeys: 'keys',
    rhythm: 'rhythm',
    rhythmghl: 'rhythmghl',
    single: 'guitar',
    vocals: 'vocals',
}

export const slotNames: Record<string, string> = {
    bass: 'Bass',
    bassghl: 'GHL Bass',
    drums: 'Drums',
    guitar: 'Guitar',
    guitarcoop: 'Co-op Guitar',
    guitarcoopghl: 'GHL Co-op',
    guitarghl: 'GHL Guitar',
    keys: 'Keys',
    rhythm: 'Rhythm',
    rhythmghl: 'GHL Rhythm',
    vocals: 'Vocals',
}

export const difficulties = ['Easy', 'Medium', 'Hard', 'Expert']

// splitSection splits a chart section such as "HardSingle" into its difficulty and instrument.
export const splitSection = (section: string) => {
    const difficulty = difficulties.find((d) => section.startsWith(d))
    return difficulty ? { difficulty, instrument: section.slice(difficulty.length) } : null
}

export const logLevels = ['trace', 'debug', 'info', 'warn', 'error', 'fatal', 'panic']

// partNames names parts that share another part's icon slot but aren't that part.
const partNames: Record<string, string> = { prokeys: 'Pro Keys' }

export const getInstrumentPrettyName = (name: string) => {
    const key = name.toLowerCase()
    return partNames[key] ?? slotNames[slotOf[key]] ?? name
}

// describeSections names chart sections such as "HardSingle" the way players would, hardest first:
// "Guitar (Hard, Medium), Bass (Hard)".
export const describeSections = (sections: string[]) => {
    const byInstrument = new Map<string, Set<string>>()
    for (const section of sections) {
        const parts = splitSection(section)
        if (!parts) continue
        const name = getInstrumentPrettyName(parts.instrument)
        byInstrument.set(name, (byInstrument.get(name) ?? new Set<string>()).add(parts.difficulty))
    }

    const hardestFirst = [...difficulties].reverse()
    return [...byInstrument]
        .map(([name, diffs]) => `${name} (${hardestFirst.filter((d) => diffs.has(d)).join(', ')})`)
        .join(', ')
}
