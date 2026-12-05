import { CancelError } from '@wailsio/runtime'
import { describe, expect, it } from 'vitest'

import { errorCode, errorMessage } from './errors'

describe('errorCode', () => {
    it("reads the code marshalError puts on the rejection's cause", () => {
        expect(errorCode(new Error('sync stopped', { cause: { code: 'canceled' } }))).toBe('canceled')
    })

    it('treats a call cancelled on the JS side as canceled', () => {
        expect(errorCode(new CancelError('Promise cancelled.'))).toBe('canceled')
    })

    it('is undefined for an untagged or non-Error rejection', () => {
        expect(errorCode(new Error('boom'))).toBeUndefined()
        expect(errorCode('boom')).toBeUndefined()
    })
})

describe('errorMessage', () => {
    it('stringifies anything rejected', () => {
        expect(errorMessage(new Error('boom'))).toBe('boom')
        expect(errorMessage('plain')).toBe('plain')
    })

    it('gives a sync folder that already holds songs its own advice', () => {
        const err = new Error('library: this folder already contains songs', { cause: { code: 'libraryPathHasSongs' } })
        expect(errorMessage(err)).toMatch(/^This folder already contains songs\. .* pick an empty folder\.$/)
    })
})
