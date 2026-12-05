import { FC, ReactNode } from 'react'

import { openExternal } from '@utils/open-external'

// The webview can't navigate away, so external links open in the system browser.
export const ExternalLink: FC<{ children: ReactNode; className?: string; href: string }> = ({
    children,
    className = '',
    href,
}) => (
    <button
        className={`font-medium text-sky-600 transition-colors hover:text-sky-500 dark:text-sky-400 dark:hover:text-sky-300 ${className}`}
        onClick={() => void openExternal(href)}
        type="button"
    >
        {children}
    </button>
)
