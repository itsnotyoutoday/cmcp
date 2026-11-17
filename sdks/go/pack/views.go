package pack

import "math"

// View angles (degrees from the bow) of the named views (spec 7.7).
var viewAngles = []struct {
	Name  string
	Angle float64
}{{"front", 0}, {"front-quarter", 45}, {"side", 90}, {"rear-quarter", 135}, {"rear", 180}}

func fold(az float64) (float64, bool) {
	az = math.Mod(az, 360)
	if az < 0 {
		az += 360
	}
	if az > 180 {
		return 360 - az, true
	}
	return az, false
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// SelectView picks the view of a multi-view sprite for an observer (spec 7.7): az is the aspect
// azimuth clockwise from the target's bow to the observer, el the observer's elevation above
// the target's plane. el >= 60 uses "top", el <= -60 "bottom" when available; otherwise the
// nearest of front/front-quarter/side/rear-quarter/rear, folding azimuths above 180 onto the
// starboard side with mirror set. Ties pick the smaller angle.
func SelectView(available []string, az, el float64) (view string, mirror bool) {
	if el >= 60 && has(available, "top") {
		return "top", false
	}
	if el <= -60 && has(available, "bottom") {
		return "bottom", false
	}
	a, mirror := fold(az)
	bestD, bestAng, best := math.Inf(1), math.Inf(1), ""
	for _, v := range viewAngles {
		if !has(available, v.Name) {
			continue
		}
		d := math.Abs(a - v.Angle)
		if d < bestD || (d == bestD && v.Angle < bestAng) {
			bestD, bestAng, best = d, v.Angle, v.Name
		}
	}
	if best == "" {
		if len(available) > 0 {
			return available[0], mirror
		}
		return "", mirror
	}
	return best, mirror
}

// ViewWeight is one view of a cross-fade.
type ViewWeight struct {
	View   string
	Weight float64
}

// BlendViews returns the two nearest views with cross-fade weights summing to 1, nearest first
// (w1 = d2/(d1+d2)); one view when only one exists or the angle matches exactly.
func BlendViews(available []string, az float64) []ViewWeight {
	a, _ := fold(az)
	type dv struct {
		d    float64
		ang  float64
		name string
	}
	var ds []dv
	for _, v := range viewAngles {
		if has(available, v.Name) {
			ds = append(ds, dv{math.Abs(a - v.Angle), v.Angle, v.Name})
		}
	}
	// stable selection sort by (d, angle)
	for i := range ds {
		for j := i + 1; j < len(ds); j++ {
			if ds[j].d < ds[i].d || (ds[j].d == ds[i].d && ds[j].ang < ds[i].ang) {
				ds[i], ds[j] = ds[j], ds[i]
			}
		}
	}
	switch {
	case len(ds) == 0:
		return nil
	case len(ds) == 1 || ds[0].d == 0:
		return []ViewWeight{{ds[0].name, 1}}
	}
	d1, d2 := ds[0].d, ds[1].d
	return []ViewWeight{{ds[0].name, d2 / (d1 + d2)}, {ds[1].name, d1 / (d1 + d2)}}
}

// ApparentFraction is the width of a contact on the viewscreen as a fraction of the screen
// width: (size/distance)/(2 tan(fov/2)) clamped to [0.01, 0.8] (spec 7.8).
func ApparentFraction(sizeM, distanceM, fovDeg float64) float64 {
	v := (sizeM / distanceM) / (2 * math.Tan(fovDeg*math.Pi/360))
	return math.Max(0.01, math.Min(0.8, v))
}

// Project maps a contact's relative bearing to viewscreen coordinates (0..1 from the top left)
// and reports whether it is inside the field of view (spec 7.8). aspect is height/width.
func Project(relAz, relMark, fovDeg, aspect float64) (x, y float64, visible bool) {
	az := relAz
	if az > 180 {
		az -= 360
	}
	t := math.Tan(fovDeg * math.Pi / 360)
	visible = math.Abs(az) < fovDeg/2 && math.Abs(math.Tan(relMark*math.Pi/180)) < t*aspect
	x = 0.5 + math.Tan(az*math.Pi/180)/(2*t)
	y = 0.5 - math.Tan(relMark*math.Pi/180)/(2*t*aspect)
	return
}
