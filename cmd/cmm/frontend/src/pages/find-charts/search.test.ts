import { describe, expect, it } from 'vitest'

import * as model from '@wails/pkg/model/models'

import { allSources, bulkDownloads, searchProgress, sourcesLabel, summarizeResults } from './search'

// result builds a search result with one listing, taking that listing's fields alongside its own.
const result = ({
    md5 = '',
    source = model.Source.SourceChorus,
    sourceID = '1',
    ...fields
}: Partial<model.SearchResult> & Partial<Pick<model.Listing, 'md5' | 'source' | 'sourceID'>>) =>
    model.SearchResult.createFrom({
        listings: [model.Listing.createFrom({ md5, source, sourceID })],
        matchesRequirements: true,
        ...fields,
    })

describe('bulkDownloads', () => {
    it.each([
        { name: 'new chart', song: { sourceID: '1' }, want: true },
        { name: 'unknown requirements', song: { isUnknown: true, matchesRequirements: false }, want: true },
        { name: 'exact duplicate', song: { duplicate: model.DuplicateKind.DuplicateExact }, want: false },
        { name: 'partial duplicate', song: { duplicate: model.DuplicateKind.DuplicatePartial }, want: false },
        { name: 'blocked', song: { blocked: 'identical notes' }, want: false },
        { name: 'not matching', song: { matchesRequirements: false }, want: false },
        { name: 'manual download', song: { directDownload: false }, want: false },
        { name: 'queued', song: { sourceID: 'queued' }, want: false },
    ])('$name', ({ song, want }) => {
        const queued = new Set([`${model.Source.SourceChorus}:queued`])
        expect(bulkDownloads([result({ directDownload: true, ...song })], queued)).toHaveLength(want ? 1 : 0)
    })
})

const none = { showBlocked: false, showDuplicates: false, showNonMatching: false, sortByDownloads: false }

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

    it("sorts by each song's most downloaded shown chart", () => {
        const few = result({ downloads: 5, sourceID: 'few' })
        const grouped = result({ downloads: 1, sourceID: 'grouped' })
        grouped.others = [result({ downloads: 50, sourceID: 'other' })]
        const chorus = result({ sourceID: 'chorus' })
        const { visible } = summarizeResults([chorus, few, grouped], allSources, { ...none, sortByDownloads: true })
        expect(visible.map((song) => song.listings[0].sourceID)).toEqual(['grouped', 'few', 'chorus'])
    })

    it('leads with the best shown chart when the recommended one is hidden', () => {
        const song = result({ matchesRequirements: false, sourceID: 'failing' })
        song.others = [result({ isUnknown: true, matchesRequirements: false, sourceID: 'unknown' })]
        const { visible } = summarizeResults([song], allSources, none)
        expect(visible.map((shown) => shown.listings[0].sourceID)).toEqual(['unknown'])
    })

    it("filters a song's other charts by the same toggles", () => {
        const song = result({})
        song.others = [result({ blocked: 'identical notes', sourceID: '2' }), result({ sourceID: '3' })]
        const { visible } = summarizeResults([song], allSources, none)
        expect(visible[0].others?.map((other) => other.listings[0].sourceID)).toEqual(['3'])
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
