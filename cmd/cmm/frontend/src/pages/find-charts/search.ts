import { CancellablePromise } from '@wailsio/runtime'

import { queueKey, resultKey } from '@utils/downloads'
import { Search } from '@wails/cmd/cmm/app'
import * as model from '@wails/pkg/model/models'

// allSources are the chart sources a search can cover, in display order.
export const allSources = [model.Source.SourceChorus, model.Source.SourceRhythmVerse]

// bulkDownloads picks what "Download all" queues from the shown songs: each one's recommended chart, unless
// it's in the library, blocked, short of the requirements (ingest would archive it), manual-only or queued.
export const bulkDownloads = (visible: model.SearchResult[], queued: Set<string>) =>
    visible.filter(
        (song) =>
            !song.duplicate &&
            !song.blocked &&
            (song.matchesRequirements || song.isUnknown) &&
            song.directDownload &&
            !queued.has(queueKey(song))
    )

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
    sortByDownloads: boolean
}

// mostDownloads is the most downloads among a song's shown charts, recommended or not.
const mostDownloads = (song: model.SearchResult) =>
    Math.max(song.downloads, ...(song.others ?? []).map((other) => other.downloads))

// summarizeResults picks the results to show, once each and in order, and describes the rest: summary
// breaks the count down and hiddenBy names the toggles hiding results.
export const summarizeResults = (results: model.SearchResult[], sources: string[], filters: ResultFilters) => {
    const { showBlocked, showDuplicates, showNonMatching, sortByDownloads } = filters
    const counts = { blocked: 0, duplicate: 0, matching: 0, notMatching: 0, unknown: 0 }
    const seen = new Set<string>()
    const visible: model.SearchResult[] = []
    // Unknown songs show regardless of the requirements toggle; they may well match.
    const shown = (song: model.SearchResult) =>
        (showBlocked || !song.blocked) &&
        (showDuplicates || !song.duplicate) &&
        (song.isUnknown || song.matchesRequirements || showNonMatching)

    for (const song of results) {
        // The latest charts come from every source; only the chosen ones' are shown.
        if (!song.listings.some((listing) => sources.includes(listing.source))) continue

        // Each song counts once, so the breakdown adds up to the total: blocked and in-library songs
        // aren't counted as (not) matching, shown or not.
        if (song.blocked) counts.blocked++
        else if (song.duplicate) counts.duplicate++
        else if (song.isUnknown) counts.unknown++
        else if (song.matchesRequirements) counts.matching++
        else counts.notMatching++

        const id = resultKey(song)
        // The best chart the toggles let through leads the song, so a hidden recommended chart can't hide the rest.
        const [top, ...others] = [song, ...(song.others ?? [])].filter(shown)

        if (top && !seen.has(id)) {
            seen.add(id)
            visible.push(song.others ? new model.SearchResult({ ...top, others }) : top)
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

    // Sorting is stable, so songs with equal downloads (every Chorus-only one) keep their order.
    if (sortByDownloads) visible.sort((a, b) => mostDownloads(b) - mostDownloads(a))

    return { hiddenBy, summary, visible }
}
