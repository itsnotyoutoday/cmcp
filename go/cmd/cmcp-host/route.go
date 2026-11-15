package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Route kinds.
const (
	rBlob         = "blob"
	rIndex        = "index"
	rWelcome      = "welcome"
	rEntitlements = "entitlements"
	rSign         = "sign"
	rAssemble     = "assemble"
)

type route struct {
	Kind string
	SHA  string // 64 lower-case hex for blob and sign
}

var (
	reSHA  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reBase = regexp.MustCompile(`^/([A-Za-z0-9._~-]+(/[A-Za-z0-9._~-]+)*)?$`)
)

// validBase checks the base path against the Welcome.assets.base grammar and rejects dot segments.
func validBase(b string) error {
	if !reBase.MatchString(b) {
		return fmt.Errorf("base %q must match %s", b, reBase)
	}
	for _, seg := range strings.Split(b, "/") {
		if seg == "." || seg == ".." {
			return fmt.Errorf("base %q has a dot segment", b)
		}
	}
	return nil
}

// normBase returns base without a trailing slash ("/" becomes "").
func normBase(b string) string { return strings.TrimSuffix(b, "/") }

// parseRoute maps a decoded URL path to a route. The grammar is exact (spec 8.4): there is no
// filesystem path in it at all, only a 64-hex content hash, so a request can never name a file.
// Anything else (extra slashes, dot segments, upper-case hex, encoded separators, NUL, backslash) is not a route.
func parseRoute(base, p string) (route, bool) {
	base = normBase(base)
	if !strings.HasPrefix(p, base+"/") {
		return route{}, false
	}
	rest := p[len(base):]
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		ok := c == '/' || c == '.' || c == '-' || c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !ok {
			return route{}, false
		}
	}
	switch rest {
	case "/index.json":
		return route{Kind: rIndex}, true
	case "/welcome.json":
		return route{Kind: rWelcome}, true
	case "/entitlements":
		return route{Kind: rEntitlements}, true
	case "/assemble":
		return route{Kind: rAssemble}, true
	}
	if h, ok := strings.CutPrefix(rest, "/blob/"); ok && reSHA.MatchString(h) {
		return route{Kind: rBlob, SHA: h}, true
	}
	if h, ok := strings.CutPrefix(rest, "/sign/"); ok && reSHA.MatchString(h) {
		return route{Kind: rSign, SHA: h}, true
	}
	return route{}, false
}

// safeRel validates a file name taken from a manifest or the command line before it is joined to a
// directory: no absolute paths, no drive letters, no backslashes, no NUL, no empty or dot segments.
func safeRel(name string) (string, bool) {
	if name == "" || len(name) > 255 || strings.ContainsAny(name, "\x00\\:") || strings.HasPrefix(name, "/") {
		return "", false
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", false
		}
	}
	return name, true
}

// within reports whether abs (already symlink-resolved) is root or inside it.
func within(root, abs string) bool {
	if abs == root {
		return true
	}
	return strings.HasPrefix(abs, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator))
}

// resolveInRoot joins rel to root and returns the real path only if, after resolving every symlink,
// it is still inside root. rootReal must itself be symlink-resolved.
func resolveInRoot(rootReal, rel string) (string, error) {
	r, ok := safeRel(rel)
	if !ok {
		return "", fmt.Errorf("unsafe name %q", rel)
	}
	joined := filepath.Join(rootReal, filepath.FromSlash(r))
	real, err := filepath.EvalSymlinks(joined)
	if err != nil {
		return "", err
	}
	if !within(rootReal, real) {
		return "", fmt.Errorf("%q escapes the content root", rel)
	}
	return real, nil
}

var errNotRegular = fmt.Errorf("not a regular file")

func statRegular(p string) (os.FileInfo, error) {
	fi, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, errNotRegular
	}
	return fi, nil
}
