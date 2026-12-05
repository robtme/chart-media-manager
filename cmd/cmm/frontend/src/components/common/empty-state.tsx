import { ComponentType, FC } from 'react'

type EmptyStateProps = {
    description?: string
    icon: ComponentType<{ className?: string }>
    title: string
}

export const EmptyState: FC<EmptyStateProps> = ({ description, icon: Icon, title }) => (
    <div className="py-12 text-center">
        <Icon className="mx-auto h-12 w-12 text-gray-400 dark:text-gray-500" />
        <h3 className="mt-2 text-sm font-semibold text-gray-900 dark:text-gray-100">{title}</h3>
        {description && <p className="mt-1 text-sm text-gray-500 dark:text-gray-400">{description}</p>}
    </div>
)
