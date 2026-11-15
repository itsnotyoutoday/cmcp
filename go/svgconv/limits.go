package svgconv

// Limits bound the input and the output. The output limits are those of
// spec 7.2.2 (raster.DefaultLimits); the input limits keep a hostile file from
// costing more than a bounded amount of time and memory.
type Limits struct {
	MaxInputBytes int // size of the SVG file
	MaxElements   int // XML elements
	MaxAttrs      int // attributes on one element
	MaxXMLDepth   int // XML nesting
	MaxOps        int // element visits during conversion (bounds <use> expansion)

	MaxJSONBytes int     // output document
	MaxPathBytes int     // one path's data string
	MaxSegments  int     // segments in one path
	MaxPoints    int     // points in one polygon/polyline
	MaxShapes    int     // shapes, groups included, in one sprite body
	MaxLayers    int     // layers in one body
	MaxDepth     int     // group and clip nesting
	MaxStops     int     // gradient stops
	MaxZones     int     // zones plus glows in one body
	MaxCoord     float64 // |coordinate|
}

// DefaultLimits returns the limits used unless the caller overrides them.
func DefaultLimits() Limits {
	return Limits{
		MaxInputBytes: 8 << 20,
		MaxElements:   200_000,
		MaxAttrs:      256,
		MaxXMLDepth:   96,
		MaxOps:        600_000,

		MaxJSONBytes: 1 << 20,
		MaxPathBytes: 256 << 10,
		MaxSegments:  50_000,
		MaxPoints:    50_000,
		MaxShapes:    4096,
		MaxLayers:    64,
		MaxDepth:     12,
		MaxStops:     32,
		MaxZones:     256,
		MaxCoord:     1e6,
	}
}
