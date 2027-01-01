import * as source from './engine.js'

const RhythmicReadingCore = source.default ?? globalThis.RhythmicReadingCore
const { name, version, prepare, pages, boundaries, layout, hasSegmenter } = RhythmicReadingCore
export { RhythmicReadingCore, name, version, prepare, pages, boundaries, layout, hasSegmenter }
export default RhythmicReadingCore
