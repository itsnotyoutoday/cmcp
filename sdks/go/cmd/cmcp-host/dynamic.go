package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Dynamic service (spec 8.5), enabled with --dynamic. The contract, exactly:
//
//	GET  B/entitlements            Authorization: Bearer <token>   (only when --entitlements is given)
//	     200 {"format":1,"player":P,"packs":[packref+signed url],"sounds":[packref+signed url]}
//	GET  B/sign/<sha256>           same authentication; the blob must be one the token is entitled to
//	     200 {"sha256":H,"exp":UNIX,"url":"<origin>B/blob/H?exp=UNIX&sig=SIG"}
//	GET  B/assemble?base=<layout pack id>&ship=<ship>              (only when --overlays is given)
//	     200 packref of a layout pack assembled on demand (base pack + the ship's token overlay),
//	     published at B/blob/<its sha256> like any other blob
//
// SIG = base64url-without-padding( HMAC-SHA256(sign-key, "<sha256>\n<exp>") ). A blob URL carrying exp/sig
// past its exp answers 403, a bad signature answers 403, and with --require-sign a blob URL without a
// signature answers 403. Without any of that the blob contract of 8.4 is unchanged. All dynamic answers are
// Cache-Control: no-store; 401 carries WWW-Authenticate: Bearer.

type entitlement struct {
	Player string   `json:"player"`
	Packs  []string `json:"packs"` // pack ids; "*" means all
}

type entitlementFile struct {
	Tokens map[string]entitlement `json:"tokens"`
}

type overlayFile struct {
	Ships map[string]map[string]any `json:"ships"`
}

func loadJSONFile(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (s *Server) signature(sha string, exp int64) string {
	m := hmac.New(sha256.New, s.cfg.SignKey)
	m.Write([]byte(sha + "\n" + strconv.FormatInt(exp, 10)))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Server) signedURL(origin, sha string) (string, int64) {
	exp := time.Now().Add(s.cfg.SignTTL).Unix()
	return origin + normBase(s.cfg.Base) + "/blob/" + sha + "?exp=" + strconv.FormatInt(exp, 10) + "&sig=" + s.signature(sha, exp), exp
}

// checkSig returns 0 if the request may proceed, else the status and reason.
func (s *Server) checkSig(r *http.Request, sha string) (int, string) {
	if !s.cfg.Dynamic || len(s.cfg.SignKey) == 0 {
		return 0, ""
	}
	q := r.URL.Query()
	expS, sg := q.Get("exp"), q.Get("sig")
	if expS == "" && sg == "" {
		if s.cfg.RequireSign {
			return http.StatusForbidden, "signature_required"
		}
		return 0, ""
	}
	exp, err := strconv.ParseInt(expS, 10, 64)
	if err != nil || sg == "" {
		return http.StatusForbidden, "bad_signature"
	}
	if !hmac.Equal([]byte(sg), []byte(s.signature(sha, exp))) {
		return http.StatusForbidden, "bad_signature"
	}
	if time.Now().Unix() > exp {
		return http.StatusForbidden, "expired"
	}
	return 0, ""
}

// authenticate returns the entitlement for the request, or writes 401 and returns false.
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request, ri *reqInfo) (entitlement, bool) {
	if s.cfg.Entitle == nil {
		return entitlement{Player: "anonymous", Packs: []string{"*"}}, true
	}
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if e, ok := s.cfg.Entitle.Tokens[tok]; ok && tok != "" {
		ri.note("player=" + e.Player)
		return e, true
	}
	w.Header().Set("WWW-Authenticate", `Bearer realm="cmcp"`)
	s.errJSON(w, ri, http.StatusUnauthorized, "unauthorized")
	return entitlement{}, false
}

func (e entitlement) allows(owners []string) bool {
	for _, p := range e.Packs {
		if p == "*" {
			return true
		}
		for _, o := range owners {
			if o == p {
				return true
			}
		}
	}
	return false
}

func (s *Server) writeJSON(w http.ResponseWriter, ri *reqInfo, code int, v any) {
	b, _ := json.MarshalIndent(v, "", " ")
	h := w.Header()
	h.Set("Content-Type", ctJSON)
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(b)+1))
	w.WriteHeader(code)
	w.Write(append(b, '\n'))
}

func (s *Server) errJSON(w http.ResponseWriter, ri *reqInfo, code int, err string) {
	ri.note("error=" + err)
	s.writeJSON(w, ri, code, map[string]any{"err": err})
}

func (s *Server) handleEntitlements(w http.ResponseWriter, r *http.Request, ri *reqInfo, origin string) {
	e, ok := s.authenticate(w, r, ri)
	if !ok {
		return
	}
	st := s.store()
	packs, sounds := st.refs(indexView{Origin: origin, Base: s.cfg.Base, Active: s.faults.Active})
	filter := func(in []PackRef) []PackRef {
		out := []PackRef{}
		for _, p := range in {
			if !e.allows([]string{p.ID}) {
				continue
			}
			if len(s.cfg.SignKey) > 0 {
				p.URL, _ = s.signedURL(origin, p.SHA256)
			}
			out = append(out, p)
		}
		return out
	}
	s.writeJSON(w, ri, 200, map[string]any{"format": 1, "player": e.Player, "packs": filter(packs), "sounds": filter(sounds)})
}

func (s *Server) handleSign(w http.ResponseWriter, r *http.Request, ri *reqInfo, rt route, origin string) {
	if len(s.cfg.SignKey) == 0 {
		s.errJSON(w, ri, http.StatusNotFound, "signing_disabled")
		return
	}
	e, ok := s.authenticate(w, r, ri)
	if !ok {
		return
	}
	b := s.lookup(rt.SHA)
	if b == nil {
		s.errJSON(w, ri, http.StatusNotFound, "not_found")
		return
	}
	if !e.allows(b.Owners) {
		s.errJSON(w, ri, http.StatusForbidden, "not_entitled")
		return
	}
	u, exp := s.signedURL(origin, rt.SHA)
	ri.note("signed exp=" + strconv.FormatInt(exp, 10))
	s.writeJSON(w, ri, 200, map[string]any{"sha256": rt.SHA, "exp": exp, "url": u})
}

var (
	reShip  = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	reDocID = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	maxAsm  = 256
)

func (s *Server) handleAssemble(w http.ResponseWriter, r *http.Request, ri *reqInfo, origin string) {
	if s.cfg.Overlays == nil {
		s.errJSON(w, ri, http.StatusNotFound, "assembly_disabled")
		return
	}
	e, ok := s.authenticate(w, r, ri)
	if !ok {
		return
	}
	q := r.URL.Query()
	baseID, ship := q.Get("base"), q.Get("ship")
	if !reDocID.MatchString(baseID) || !reShip.MatchString(ship) {
		s.errJSON(w, ri, http.StatusBadRequest, "bad_request")
		return
	}
	overlay, ok := s.cfg.Overlays.Ships[ship]
	if !ok {
		s.errJSON(w, ri, http.StatusNotFound, "unknown_ship")
		return
	}
	if !e.allows([]string{baseID}) {
		s.errJSON(w, ri, http.StatusForbidden, "not_entitled")
		return
	}
	st := s.store()
	var base *PackRef
	for i := range st.Packs {
		if st.Packs[i].ID == baseID && st.Packs[i].Kind == kindLayout {
			base = &st.Packs[i]
		}
	}
	if base == nil {
		s.errJSON(w, ri, http.StatusNotFound, "not_found")
		return
	}
	bb := st.Blobs[base.SHA256]
	data, err := readBlob(bb)
	if err != nil {
		s.errJSON(w, ri, http.StatusInternalServerError, "internal")
		return
	}
	var doc map[string]any
	if json.Unmarshal(data, &doc) != nil {
		s.errJSON(w, ri, http.StatusInternalServerError, "internal")
		return
	}
	id := baseID + "-" + ship
	if len(id) > 64 {
		id = id[:64]
	}
	doc["id"] = id
	toks, _ := doc["tokens"].(map[string]any)
	if toks == nil {
		toks = map[string]any{}
	}
	for k, v := range overlay {
		toks[k] = v
	}
	doc["tokens"] = toks
	out, _ := json.Marshal(doc)
	if s.schemas != nil {
		if errs := s.schemas.Validate("layout-pack.json", doc); len(errs) > 0 {
			ri.note("assembled pack invalid: " + errs[0])
			s.errJSON(w, ri, http.StatusUnprocessableEntity, "assembled_pack_invalid")
			return
		}
	}
	sha := sha256hex(out)
	s.mu.Lock()
	if len(s.assembled) >= maxAsm {
		s.assembled = map[string]*Blob{}
	}
	s.assembled[sha] = &Blob{SHA: sha, Size: int64(len(out)), Data: out, CType: ctJSON, Rel: "(assembled " + id + ")", Owners: []string{baseID, id}}
	s.mu.Unlock()
	ref := PackRef{ID: id, Kind: kindLayout, Version: base.Version, SHA256: sha, Size: int64(len(out)), Needs: base.Needs}
	ref.URL = origin + normBase(s.cfg.Base) + "/blob/" + sha
	if len(s.cfg.SignKey) > 0 {
		ref.URL, _ = s.signedURL(origin, sha)
	}
	ri.note("assembled " + id + " sha=" + short(sha))
	s.writeJSON(w, ri, 200, ref)
}
