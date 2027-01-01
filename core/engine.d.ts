export as namespace RhythmicReadingCore
export const name: 'Rhythmic Reading Core'
export const version: '0.6.1'
export const hasSegmenter: boolean
export type Density = 0 | 1 | 2 | 3 | 4
export type Measure = 'auto' | 'short' | 'standard' | 'wide'
/** Half-open UTF-16 indices relative to the containing string. */
export interface Interval {
  start: number
  end: number
}
export interface Run extends Interval {
  strength: 0 | 0.5 | 1
}
export interface Keep extends Interval {
  kind: 'term' | 'compound' | 'word' | 'phrase' | 'tail' | 'opening' | 'unit' | 'idiom' | 'hyphen'
}
export interface Paragraph {
  text: string
  offset: number
}
export interface Composed extends Paragraph {
  runs: Run[]
  keeps: Keep[]
}
export interface Options {
  rapid?: boolean
  density?: Density
  /** Available width in approximate full-width characters. */
  columns?: number
}
export interface Preparation {
  model?: boolean
  terms?: readonly string[]
  /** Absolute intervals in the source text. */
  protectedRanges?: readonly Interval[]
}
export interface Snapshot extends Readonly<Paragraph> {
  readonly runs: readonly Readonly<Run>[]
  readonly keeps: readonly Readonly<Keep>[]
}
export interface ReadingDocument {
  /** Immutable [start, end) window. Only the latest window is retained. */
  view(start?: number, end?: number, options?: Options): readonly Snapshot[]
  readonly paragraphCount: number
  compose(options?: Options): Composed[]
  composeParagraph(index: number, options?: Options): Composed
  words(): (Paragraph & { words: Interval[] })[]
  ranges(mode?: 'leads', level?: Density): (Paragraph & { spans: (Interval & { level: 1 | 2 })[] })[]
}
export interface Layout {
  size: number
  column: number
  columns: number
  padding: number
  tracking: number
  leading: number
  paragraph: number
  latinCh: number
}
/** Lazily analyze non-empty paragraphs in independent pages. Absolute offsets are preserved. */
export function pages(text: string, options?: Preparation, size?: number): IterableIterator<ReadingDocument>
export function prepare(text: string, options?: Preparation): ReadingDocument
export function boundaries(text: string, model?: boolean): [number, number][]
export function layout(width: number, zoom?: number, measure?: Measure): Layout
