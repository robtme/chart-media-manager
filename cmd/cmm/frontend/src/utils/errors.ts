import { CancelError } from '@wailsio/runtime'

// ErrorCode is what cmd/cmm's marshalError tags the errors the UI acts on with; keep the two in step.
export type ErrorCode = 'canceled' | 'libraryPathHasSongs' | 'syncDeletesAll'

// errorCode returns the code marshalError tags a Wails rejection with, carried as the Error's cause, or undefined.
// A call cancelled on the JS side rejects with CancelError before Go answers, so it counts as canceled too.
export const errorCode = (err: unknown): ErrorCode | undefined => {
    if (err instanceof CancelError) return 'canceled'
    return err instanceof Error ? (err.cause as { code?: ErrorCode } | undefined)?.code : undefined
}

// errorMessage is what to show for anything rejected. A sync folder that already holds songs gets the
// UI's own advice, since the form it's chosen in only shows the message.
export const errorMessage = (err: unknown): string => {
    if (errorCode(err) === 'libraryPathHasSongs') {
        return 'This folder already contains songs. A sync would delete the ones the source does not list, so pick an empty folder.'
    }
    return err instanceof Error ? err.message : String(err)
}
