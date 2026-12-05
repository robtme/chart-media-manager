import { FC } from 'react'

import { parseRichText } from '@utils/rich-text'

// RichText shows song metadata with the bold, italic and colour tags Clone Hero renders. It builds
// elements rather than injecting HTML, so a tag can never become markup.
export const RichText: FC<{ text?: string }> = ({ text = '' }) => {
    const spans = parseRichText(text)
    if (spans.length === 1 && Object.keys(spans[0]).length === 1) return <>{spans[0].text}</>

    return (
        <>
            {spans.map((span, i) => (
                <span
                    className={[
                        span.bold && 'font-bold',
                        span.italic && 'italic',
                        span.underline && 'underline',
                        span.strike && 'line-through',
                    ]
                        .filter(Boolean)
                        .join(' ')}
                    key={i}
                    style={span.color ? { color: span.color } : undefined}
                >
                    {span.text}
                </span>
            ))}
        </>
    )
}
