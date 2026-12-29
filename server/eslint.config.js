import js from "@eslint/js"
import reactHooks from "eslint-plugin-react-hooks"
import globals from "globals"
import tseslint from "typescript-eslint"

export default tseslint.config(
  { ignores: ["ui/dist", "ui/src/api.gen.ts"] },
  {
    files: ["ui/**/*.{ts,tsx}"],
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    languageOptions: { globals: globals.browser },
    plugins: { "react-hooks": reactHooks },
    rules: {
      ...reactHooks.configs.recommended.rules,
      // ui-sdk is beta: only our wrappers may touch it.
      "no-restricted-imports": ["error", { patterns: [{ group: ["@ui-sdk/*"], message: "Use src/components/ui instead." }] }],
    },
  },
  // Playwright's fixtures have a function called use, which is not React's.
  { files: ["ui/tests/**"], rules: { "react-hooks/rules-of-hooks": "off" } },
  { files: ["ui/src/components/ui/**"], rules: { "no-restricted-imports": "off" } },
)
