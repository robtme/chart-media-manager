import { ComponentProps, FC, useState } from 'react'

import { Input } from '@components/common/input'
import { toInt } from '@utils/numbers'

type NumberInputProps = {
    onValue: (value: number) => void
    value: number
} & Omit<ComponentProps<typeof Input>, 'onChange' | 'type' | 'value'>

// Holds the typed text so a cleared or partial entry ("-") isn't rewritten as 0 mid-edit; a value is
// committed only when the text parses, and the field resyncs on blur.
export const NumberInput: FC<NumberInputProps> = ({ onValue, value, ...props }) => {
    const [text, setText] = useState<string | null>(null)

    return (
        <Input
            {...props}
            onBlur={() => setText(null)}
            onChange={(e) => {
                setText(e.target.value)
                if (/^-?\d+$/.test(e.target.value)) onValue(toInt(e.target.value))
            }}
            type="number"
            value={text ?? value}
        />
    )
}
