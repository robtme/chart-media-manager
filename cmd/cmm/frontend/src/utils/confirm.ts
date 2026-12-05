import { Dialogs, System } from '@wailsio/runtime'

// Asks a yes/no question in a native dialog. Use "warning" for anything irreversible. Windows renders
// warning dialogs as a lone OK button, which would never answer "Yes", so it always asks a question.
export const confirm = async (title: string, message: string, type: 'question' | 'warning' = 'question') =>
    (await (type === 'warning' && !System.IsWindows() ? Dialogs.Warning : Dialogs.Question)({
        Buttons: [{ Label: 'Yes' }, { IsCancel: true, IsDefault: true, Label: 'No' }],
        Message: message,
        Title: title,
    })) === 'Yes'
