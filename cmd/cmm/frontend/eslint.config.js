import js from '@eslint/js'
import globals from 'globals'
import reactHooks from 'eslint-plugin-react-hooks'
import perfectionist from 'eslint-plugin-perfectionist'
import reactRefresh from 'eslint-plugin-react-refresh'
import jsxA11y from 'eslint-plugin-jsx-a11y-x'
import tseslint from 'typescript-eslint'

export default tseslint.config(
    { ignores: ['dist', 'bindings'] },
    {
        extends: [js.configs.recommended, ...tseslint.configs.recommendedTypeChecked, jsxA11y.configs.recommended],
        files: ['**/*.{ts,tsx}'],
        languageOptions: {
            ecmaVersion: 2020,
            globals: globals.browser,
            parserOptions: {
                project: ['./tsconfig.node.json', './tsconfig.app.json'],
                tsconfigRootDir: import.meta.dirname,
            },
        },
        plugins: {
            'react-hooks': reactHooks,
            'react-refresh': reactRefresh,
            perfectionist,
        },
        rules: {
            // The app doesn't use React Compiler, so only the classic hooks rules apply.
            'react-hooks/exhaustive-deps': 'warn',
            'react-hooks/rules-of-hooks': 'error',
            'react-refresh/only-export-components': ['warn', { allowConstantExport: true }],
            '@typescript-eslint/consistent-type-definitions': ['error', 'type'],
            'no-restricted-imports': ['error', { patterns: ['../*'] }],
            'perfectionist/sort-imports': [
                'error',
                { internalPattern: ['^@(assets|components|context|layouts|models|pages|utils|wails)/.+'] },
            ],
            'perfectionist/sort-interfaces': ['error'],
            'perfectionist/sort-jsx-props': ['error'],
            'perfectionist/sort-named-imports': ['error'],
            'perfectionist/sort-objects': ['error', { type: 'alphabetical' }],
            'perfectionist/sort-object-types': ['error', { type: 'alphabetical' }],
            'no-unused-vars': 'off',
            '@typescript-eslint/no-unused-vars': [
                'error',
                {
                    args: 'all',
                    argsIgnorePattern: '^_',
                    caughtErrors: 'all',
                    caughtErrorsIgnorePattern: '^_',
                    destructuredArrayIgnorePattern: '^_',
                    varsIgnorePattern: '^_',
                    ignoreRestSiblings: true,
                },
            ],
        },
    }
)
