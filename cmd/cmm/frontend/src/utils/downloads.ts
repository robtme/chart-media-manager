import * as model from '@wails/pkg/model/models'

// queueKey identifies a result across sources, whose IDs are plain numbers that can coincide.
export const queueKey = (result: model.SearchResult) => `${result.listings[0].source}:${result.listings[0].sourceID}`

// resultKey identifies a chart: by its md5 when the source gives one, so the same chart from two sources
// shows once, else by queueKey.
export const resultKey = (result: model.SearchResult) => result.listings[0].md5 || queueKey(result)
