import { CancellablePromise } from '@wailsio/runtime'

import { resultKey } from '@utils/downloads'
import { Search } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

// allSources are the chart sources a search can cover, in display order.
export const allSources = [model.Source.SourceChorus, model.Source.SourceRhythmVerse]

// searchProgress describes a running search for the status line: how long it's taken, and once it's
// slow, that it won't wait on a source forever.
export const searchProgress = (elapsed: number) =>
    elapsed < 1 ? '' : elapsed < 5 ? `${elapsed}s` : `${elapsed}s · slow sources are skipped`

// sourcesLabel names the sources a search covers.
export const sourcesLabel = (sources: model.Source[]) =>
    sources.length === allSources.length ? 'all sources' : sources.join(' and ')

export type SearchForm = {
    album: string
    albumSlug: string
    artist: string
    charter: string
    // query is the free-text search, empty in advanced mode.
    query: string
}

// search runs the form against the given sources. Go returns an error, never a nil response.
export const search = (sources: model.Source[], scope: model.SearchScope, form: SearchForm) =>
    Search(scope, model.SearchRequest.createFrom({ ...form, sources })) as CancellablePromise<model.SearchResponse>

type ResultFilters = {
    showBlocked: boolean
    showDuplicates: boolean
    showNonMatching: boolean
}

// summarizeResults picks the results to show, once each, and describes the rest: summary breaks the count
// down and hiddenBy names the toggles hiding results.
export const summarizeResults = (results: model.SearchResult[], sources: string[], filters: ResultFilters) => {
    const { showBlocked, showDuplicates, showNonMatching } = filters
    const counts = { blocked: 0, duplicate: 0, matching: 0, notMatching: 0, unknown: 0 }
    const seen = new Set<string>()
    const visible: model.SearchResult[] = []

    for (const song of results) {
        // The latest charts come from every source; only the chosen ones' are shown.
        if (!sources.includes(song.source)) continue

        const duplicate = !!song.duplicate

        // Each song counts once, so the breakdown adds up to the total: blocked and in-library songs
        // aren't counted as (not) matching, shown or not.
        if (song.blocked) {
            counts.blocked++
            if (!showBlocked) continue
        } else if (duplicate) counts.duplicate++
        else if (song.isUnknown) counts.unknown++
        else if (song.matchesRequirements) counts.matching++
        else counts.notMatching++

        // Unknown songs show regardless of the requirements toggle; they may well match.
        const show = (song.isUnknown || song.matchesRequirements || showNonMatching) && (showDuplicates || !duplicate)
        const id = resultKey(song)

        if (show && !seen.has(id)) {
            seen.add(id)
            visible.push(song)
        }
    }

    // Only worth breaking down when something didn't match.
    const breakdown = [
        counts.notMatching > 0 && `${counts.notMatching} not matching`,
        counts.unknown > 0 && `${counts.unknown} unknown`,
        counts.duplicate > 0 && `${counts.duplicate} in library${showDuplicates ? '' : ' (hidden)'}`,
        counts.blocked > 0 && `${counts.blocked} blocked${showBlocked ? '' : ' (hidden)'}`,
    ].filter(Boolean)
    const summary = breakdown.length ? `: ${[`${counts.matching} matching`, ...breakdown].join(', ')}` : ''

    // The toggles hiding results, for when nothing is left to show.
    const hiddenBy = [
        counts.blocked > 0 && !showBlocked && '"Show blocked"',
        counts.duplicate > 0 && !showDuplicates && '"Show duplicates"',
        counts.notMatching > 0 && !showNonMatching && '"Show non-matching"',
    ].filter(Boolean)

    return { hiddenBy, summary, visible }
}
