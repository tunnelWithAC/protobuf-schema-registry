import { describe, expect, it } from 'vitest'

import { highlightProto } from './highlight'

describe('highlightProto', () => {
  it('colours protobuf syntax with the design tokens', async () => {
    const lines = await highlightProto(
      'syntax = "proto3";\n// hi\nmessage GreetRequest {\n  string name = 1;\n}\n',
    )
    const colorOf = (text: string) =>
      lines
        .flat()
        .find((t) => t.content.trim() === text)
        ?.color?.toLowerCase()

    expect(lines).toHaveLength(6) // trailing newline yields an empty last line
    expect(colorOf('syntax')).toBe('#8a2bb0')
    expect(colorOf('"proto3"')).toBe('#a3471b')
    expect(colorOf('GreetRequest')).toBe('#1f6f5c')
    expect(colorOf('1')).toBe('#2450c8')
    const comment = lines[1]!.find((t) => t.content.includes('hi'))!
    expect(comment.italic).toBe(true)
    expect(lines.map((l) => l.map((t) => t.content).join(''))[3]).toBe('  string name = 1;')
  })
})
