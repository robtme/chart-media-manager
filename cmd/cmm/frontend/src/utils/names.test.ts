import { describe, expect, it } from 'vitest'

import { describeSections, getInstrumentPrettyName, splitSection } from './names'

describe('splitSection', () => {
    it('splits a section into difficulty and instrument', () => {
        expect(splitSection('HardDoubleBass')).toEqual({ difficulty: 'Hard', instrument: 'DoubleBass' })
    })

    it('returns null for a section without a difficulty', () => {
        expect(splitSection('SyncTrack')).toBeNull()
    })
})

describe('getInstrumentPrettyName', () => {
    it('names chart instruments case-insensitively and passes unknown ones through', () => {
        expect(getInstrumentPrettyName('Single')).toBe('Guitar')
        expect(getInstrumentPrettyName('Banjo')).toBe('Banjo')
    })
})

describe('describeSections', () => {
    it('groups by instrument, hardest first', () => {
        expect(describeSections(['MediumSingle', 'HardSingle', 'HardDoubleBass', 'SyncTrack'])).toBe(
            'Guitar (Hard, Medium), Bass (Hard)'
        )
    })
})
