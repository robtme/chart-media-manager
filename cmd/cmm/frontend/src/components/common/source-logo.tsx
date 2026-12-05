import { FC } from 'react'

import chorusLogo from '@assets/images/chorus.png'
import rhythmverseLogo from '@assets/images/rhythmverse.png'
import * as model from '@wails/pkg/model/models'

const logos: { [source in model.Source]?: string } = {
    [model.Source.SourceChorus]: chorusLogo,
    [model.Source.SourceRhythmVerse]: rhythmverseLogo,
}

export const SourceLogo: FC<{ className?: string; decorative?: boolean; source: model.Source }> = ({
    className = 'h-4 w-4',
    decorative,
    source,
}) => <img alt={decorative ? '' : source} className={`object-contain ${className}`} src={logos[source]} />
