// Package pack validates and interprets layout packs (spec 6, 7): the pack file, the
// expression language of 6.8, screens and nodes, sprites with token resolution and the
// tint/glow extension fields (7.2.3), view selection, blending, projection and apparent size
// (7.7, 7.8), the raster tier (7.9) and the pack limits of 7.12 and 10.3.
//
// Validation is whole-or-nothing (spec 10.2 rule 3): Parse either returns a fully checked
// Pack or an error and no partial result.
package pack

import "errors"

// ErrNotImplemented marks API that is declared but not built yet (removed as the work lands).
var ErrNotImplemented = errors.New("pack: not implemented")
