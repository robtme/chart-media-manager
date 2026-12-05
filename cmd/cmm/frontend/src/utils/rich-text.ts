// Clone Hero renders Unity rich text in song metadata, e.g. "<color=#ff5500>Charter</color>" or
// "<b>Song</b>". Only Unity's own tag names are recognised, so a title like "Love <3" is left alone.
const tagPattern =
    /<(\/?)(b|i|u|s|color|size|sup|sub|alpha|mark|font|material|br|noparse|nobr|lowercase|uppercase|smallcaps|voffset|cspace|mspace|line-height|line-indent|indent|align|pos|margin|width|rotate|sprite|link|style|gradient)(?:=([^<>]*))?>/gi

type RichSpan = {
    bold?: boolean
    color?: string
    italic?: boolean
    strike?: boolean
    text: string
    underline?: boolean
}

// safeColor accepts only a hex colour or a plain colour name, so a tag can't smuggle in other CSS.
const safeColor = (raw?: string) => {
    const value = raw?.trim().replace(/^["']|["']$/g, '')
    return value && /^(#[0-9a-f]{3,8}|[a-z]+)$/i.test(value) ? value : undefined
}

// parseRichText splits text into runs with the formatting Clone Hero would show. Tags it can't show here
// (size, font and so on) are dropped, keeping their text.
export const parseRichText = (input: string): RichSpan[] => {
    if (!input.includes('<')) return [{ text: input }]

    const spans: RichSpan[] = []
    const open: { tag: string; value?: string }[] = []
    let last = 0

    const push = (text: string) => {
        if (!text) return
        const span: RichSpan = { text }
        for (const { tag, value } of open) {
            if (tag === 'b') span.bold = true
            if (tag === 'i') span.italic = true
            if (tag === 'u') span.underline = true
            if (tag === 's') span.strike = true
            if (tag === 'color' && value) span.color = value
        }
        spans.push(span)
    }

    for (const match of input.matchAll(tagPattern)) {
        push(input.slice(last, match.index))
        last = match.index + match[0].length

        const [, closing, name, value] = match
        const tag = name.toLowerCase()

        if (closing) {
            // Unity tolerates out-of-order closes, so the latest matching tag closes.
            for (let i = open.length - 1; i >= 0; i--) {
                if (open[i].tag === tag) {
                    open.splice(i, 1)
                    break
                }
            }
        } else if (tag === 'br') {
            push(' ')
        } else {
            open.push({ tag, value: tag === 'color' ? safeColor(value) : undefined })
        }
    }

    push(input.slice(last))
    return spans
}

// stripTags is the text without any formatting tags, for tooltips, sorting and plain-text messages.
export const stripTags = (input: string) =>
    input.includes('<')
        ? parseRichText(input)
              .map((span) => span.text)
              .join('')
        : input

// songLabel names a song as "Artist - Title", plain text, for toasts, prompts and labels.
export const songLabel = (artist: string, title: string) => stripTags(`${artist} - ${title}`)
