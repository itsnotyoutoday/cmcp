package theme

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

// SemverCmp compares two versions by semver 2.0 precedence (19.10): major.minor.patch numerically; a
// pre-release is lower than its release; pre-release identifiers compare left to right (numeric below
// alphanumeric, numerics numerically, alphanumerics in ASCII order, a longer list is higher). It returns
// -1, 0 or 1. Unparseable numbers compare as 0.
func SemverCmp(a, b string) int {
	core := func(v string) ([]int, []string) {
		c, pre, _ := strings.Cut(v, "-")
		var nums []int
		for _, x := range strings.Split(c, ".") {
			n, _ := strconv.Atoi(x)
			nums = append(nums, n)
		}
		if pre == "" {
			return nums, nil
		}
		return nums, strings.Split(pre, ".")
	}
	ca, pa := core(a)
	cb, pb := core(b)
	for i := 0; i < len(ca) && i < len(cb); i++ {
		if ca[i] != cb[i] {
			if ca[i] < cb[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case pa == nil && pb == nil:
		return 0
	case pa == nil:
		return 1
	case pb == nil:
		return -1
	}
	isNum := func(s string) bool { _, err := strconv.Atoi(s); return err == nil && s != "" }
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, y := pa[i], pb[i]
		if x == y {
			continue
		}
		xn, yn := isNum(x), isNum(y)
		switch {
		case xn && yn:
			xi, _ := strconv.Atoi(x)
			yi, _ := strconv.Atoi(y)
			if xi < yi {
				return -1
			}
			return 1
		case xn != yn:
			if xn {
				return -1
			}
			return 1
		}
		if x < y {
			return -1
		}
		return 1
	}
	switch {
	case len(pa) < len(pb):
		return -1
	case len(pa) > len(pb):
		return 1
	}
	return 0
}

// Choice says which file a client fetches for a theme announcement.
type Choice struct {
	Via    string `json:"via"` // "rendition" | "combined"
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
	Inline bool   `json:"inline"`
	URL    string `json:"url"`
}

// ChooseRendition is the 19.1 rule for a client of render class cls (Hello.render.kind): with `renditions`
// present only the matching rendition is used (the combined fields are ignored) and a class without one is
// not offered (nil); without `renditions` the combined file is fetched and the client extracts its part; a
// packref with no hash at all is not offered.
func ChooseRendition(ref msg.PackRef, cls string) *Choice {
	if ref.Renditions != nil {
		var e *msg.Rendition
		switch cls {
		case ClassGPU:
			e = ref.Renditions.GPU
		case ClassCell:
			e = ref.Renditions.Cell
		}
		if e == nil {
			return nil
		}
		return &Choice{Via: "rendition", SHA256: e.SHA256, Size: e.Size, Inline: e.Inline, URL: e.URL}
	}
	if ref.SHA256 == "" {
		return nil
	}
	return &Choice{Via: "combined", SHA256: ref.SHA256, Size: ref.Size, Inline: ref.Inline, URL: ref.URL}
}

// ChooseRenditions is ChooseRendition for a peer set (a squatter bridge serving several classes): each
// distinct file is fetched once. The result maps class to its Choice; classes without one are absent.
// Fetch lists the distinct sha256 values in class order.
func ChooseRenditions(ref msg.PackRef, classes []string) (map[string]*Choice, []string) {
	out := map[string]*Choice{}
	var fetch []string
	seen := map[string]bool{}
	for _, c := range classes {
		ch := ChooseRendition(ref, c)
		if ch == nil {
			continue
		}
		out[c] = ch
		if !seen[ch.SHA256] {
			seen[ch.SHA256] = true
			fetch = append(fetch, ch.SHA256)
		}
	}
	return out, fetch
}

// Verification failures of VerifyThemeFile.
const (
	VerifyOK             = "ok"
	VerifySizeMismatch   = "size_mismatch"
	VerifyBadHash        = "bad_hash"
	VerifyWrongRendition = "wrong_rendition"
	VerifyMissingPart    = "missing_part"
)

// VerifyThemeFile checks a downloaded theme file for a client of class cls, in order: size, hash, then
// content (a rendition whose `rendition` field names another class, or a file without the part for cls).
// Any failure leaves the theme unavailable for this class (it falls back, 19.10). doc is the decoded file.
func VerifyThemeFile(ch Choice, cls string, gotSHA256 string, gotSize int, doc map[string]any) string {
	if gotSize != ch.Size {
		return VerifySizeMismatch
	}
	if gotSHA256 != ch.SHA256 {
		return VerifyBadHash
	}
	if ch.Via == "rendition" {
		if r, _ := doc["rendition"].(string); r != cls {
			return VerifyWrongRendition
		}
	}
	has := false
	switch cls {
	case ClassGPU:
		_, has = doc["port"]
	case ClassCell:
		_, has = doc["cell"]
	}
	if !has {
		return VerifyMissingPart
	}
	return VerifyOK
}

// String implements fmt.Stringer.
func (c Choice) String() string { return fmt.Sprintf("%s %s (%d bytes)", c.Via, c.SHA256[:12], c.Size) }
