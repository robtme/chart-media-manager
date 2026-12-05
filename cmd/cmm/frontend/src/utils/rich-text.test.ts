import { describe, expect, it } from 'vitest'

import { parseRichText, songLabel, stripTags } from './rich-text'

describe('parseRichText', () => {
    it.each([
        { input: 'Plain', name: 'plain text', want: [{ text: 'Plain' }] },
        { input: 'Love <3', name: 'a non-tag angle bracket', want: [{ text: 'Love <3' }] },
        { input: '<b>Bold</b> end', name: 'bold', want: [{ bold: true, text: 'Bold' }, { text: ' end' }] },
        {
            input: '<color=#ff5500>Hot</color>',
            name: 'a hex colour',
            want: [{ color: '#ff5500', text: 'Hot' }],
        },
        { input: '<color=url(x)>Odd</color>', name: 'an unsafe colour', want: [{ text: 'Odd' }] },
        { input: '<size=20>Big</size>', name: 'an unshown tag', want: [{ text: 'Big' }] },
        { input: 'a<br>b', name: 'a line break', want: [{ text: 'a' }, { text: ' ' }, { text: 'b' }] },
        {
            input: '<b><i>Both</b> italic</i>',
            name: 'out-of-order closes',
            want: [
                { bold: true, italic: true, text: 'Both' },
                { italic: true, text: ' italic' },
            ],
        },
    ])('parses $name', ({ input, want }) => {
        expect(parseRichText(input)).toEqual(want)
    })
})

describe('stripTags', () => {
    it.each([
        { input: 'Plain', want: 'Plain' },
        { input: '<b>Bold</b> and <color=red>red</color>', want: 'Bold and red' },
        { input: 'Love <3', want: 'Love <3' },
    ])('strips $input', ({ input, want }) => {
        expect(stripTags(input)).toBe(want)
    })
})

describe('songLabel', () => {
    it('joins artist and title without tags', () => {
        expect(songLabel('<b>Artist</b>', 'Title')).toBe('Artist - Title')
    })
})
