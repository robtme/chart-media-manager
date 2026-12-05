import { describe, expect, it } from 'vitest'

import { timeAgo } from './time-ago'

const now = () => Date.now() / 1000

describe('timeAgo', () => {
    it.each([
        { name: 'hours', seconds: -3 * 3600, want: '3 hours ago' },
        { name: 'yesterday', seconds: -86_400, want: 'yesterday' },
        { name: 'weeks', seconds: -14 * 86_400, want: '2 weeks ago' },
        { name: 'minutes', seconds: -120, want: '2 minutes ago' },
    ])('$name', ({ seconds, want }) => {
        expect(timeAgo(now() + seconds)).toBe(want)
    })
})
