import { beforeEach, describe, expect, it, vi } from 'vitest'

const openURL = vi.hoisted(() => vi.fn())

vi.mock('@wailsio/runtime', () => ({ Browser: { OpenURL: openURL } }))

import { openExternal } from './open-external'

describe('openExternal', () => {
    beforeEach(() => openURL.mockClear())

    it.each(['javascript:alert(1)', 'file:///etc/passwd'])('ignores %s', async (url) => {
        await openExternal(url)
        expect(openURL).not.toHaveBeenCalled()
    })

    it.each(['HTTPS://x', 'https://x'])('opens %s', async (url) => {
        await openExternal(url)
        expect(openURL).toHaveBeenCalledExactlyOnceWith(url)
    })
})
