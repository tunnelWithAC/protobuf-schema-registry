// Protobuf syntax highlighting with Shiki, loaded on demand by the file viewer so the
// rest of the app doesn't pay for it. Only the proto grammar and the JS regex engine
// are bundled (no WASM).
import type { HighlighterCore, ThemeRegistration } from 'shiki/core'

export type Token = { content: string; color?: string; italic?: boolean }

// Colours from the design canvas tokens (ui/src/index.css); all ≥ 4.5:1 on white.
const theme: ThemeRegistration = {
  name: 'psr-light',
  type: 'light',
  fg: '#14171f',
  bg: '#ffffff',
  tokenColors: [
    { scope: ['comment'], settings: { foreground: '#5f6774', fontStyle: 'italic' } },
    { scope: ['string'], settings: { foreground: '#a3471b' } },
    { scope: ['string.unquoted.proto.package'], settings: { foreground: '#14171f' } },
    { scope: ['constant.numeric'], settings: { foreground: '#2450c8' } },
    { scope: ['keyword.other', 'storage.modifier'], settings: { foreground: '#8a2bb0' } },
    { scope: ['storage.type', 'entity.name.class'], settings: { foreground: '#1f6f5c' } },
  ],
}

let highlighter: Promise<HighlighterCore> | undefined

function getHighlighter() {
  highlighter ??= Promise.all([
    import('shiki/core'),
    import('shiki/engine/javascript'),
    import('@shikijs/langs/proto'),
  ]).then(([{ createHighlighterCore }, { createJavaScriptRegexEngine }, proto]) =>
    createHighlighterCore({
      langs: [proto.default],
      themes: [theme],
      engine: createJavaScriptRegexEngine(),
    }),
  )
  return highlighter
}

/** Tokenises protobuf source into lines of coloured tokens. */
export async function highlightProto(code: string): Promise<Token[][]> {
  const h = await getHighlighter()
  const { tokens } = h.codeToTokens(code, { lang: 'proto', theme: 'psr-light' })
  return tokens.map((line) =>
    line.map((t) => ({
      content: t.content,
      color: t.color,
      // FontStyle.Italic is bit 1
      italic: ((t.fontStyle ?? 0) & 1) === 1,
    })),
  )
}
