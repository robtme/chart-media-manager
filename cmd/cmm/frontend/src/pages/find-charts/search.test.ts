import { describe, expect, it } from 'vitest'

import * as model from '@wails/pkg/model/models'

import { allSources, searchProgress, sourcesLabel, summarizeResults } from './search'

const result = (fields: Partial<model.SearchResult>) =>
    model.SearchResult.createFrom({
        matchesRequirements: true,
        source: model.Source.SourceChorus,
        sourceID: '1',
        ...fields,
    })

const none = { showBlocked: false, showDuplicates: false, showNonMatching: false }

describe('summarizeResults', () => {
    it.each([
        {
            filters: none,
            hiddenBy: [],
            name: 'all matching',
            results: [result({ sourceID: '1' }), result({ sourceID: '2' })],
            summary: '',
            visible: 2,
        },
        {
            filters: none,
            hiddenBy: ['"Show duplicates"'],
            name: 'duplicates hidden',
            results: [
                result({ duplicate: model.DuplicateKind.DuplicateExact, sourceID: '1' }),
                result({ duplicate: model.DuplicateKind.DuplicatePartial, sourceID: '2' }),
            ],
            summary: ': 0 matching, 2 in library (hidden)',
            visible: 0,
        },
        {
            filters: { ...none, showDuplicates: true },
            hiddenBy: [],
            name: 'duplicates shown',
            results: [result({ duplicate: model.DuplicateKind.DuplicateExact })],
            summary: ': 0 matching, 1 in library',
            visible: 1,
        },
        {
            filters: none,
            hiddenBy: ['"Show blocked"', '"Show non-matching"'],
            name: 'blocked and non-matching',
            results: [result({ blocked: 'bad', sourceID: '1' }), result({ matchesRequirements: false, sourceID: '2' })],
            summary: ': 0 matching, 1 not matching, 1 blocked (hidden)',
            visible: 0,
        },
        {
            filters: none,
            hiddenBy: [],
            name: 'unknown shows and the same chart counts once',
            results: [
                result({ isUnknown: true, matchesRequirements: false, md5: 'a', sourceID: '1' }),
                result({
                    isUnknown: true,
                    matchesRequirements: false,
                    md5: 'a',
                    source: model.Source.SourceRhythmVerse,
                    sourceID: '2',
                }),
            ],
            summary: ': 0 matching, 2 unknown',
            visible: 1,
        },
        {
            filters: none,
            hiddenBy: [],
            name: 'unchosen sources are skipped',
            results: [result({ source: model.Source.$zero })],
            summary: '',
            visible: 0,
        },
    ])('$name', ({ filters, hiddenBy, results, summary, visible }) => {
        const got = summarizeResults(results, allSources, filters)

        expect(got.hiddenBy).toEqual(hiddenBy)
        expect(got.summary).toBe(summary)
        expect(got.visible).toHaveLength(visible)
    })
})

describe('searchProgress', () => {
    it.each([
        { elapsed: 0, want: '' },
        { elapsed: 3, want: '3s' },
        { elapsed: 5, want: '5s · slow sources are skipped' },
    ])('$elapsed seconds', ({ elapsed, want }) => {
        expect(searchProgress(elapsed)).toBe(want)
    })
})

describe('sourcesLabel', () => {
    it.each([
        { sources: allSources, want: 'all sources' },
        { sources: [model.Source.SourceChorus], want: 'Chorus' },
    ])('$want', ({ sources, want }) => {
        expect(sourcesLabel(sources)).toBe(want)
    })
})
