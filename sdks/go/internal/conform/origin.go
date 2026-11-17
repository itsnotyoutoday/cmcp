package conform

import (
	"encoding/json"

	"github.com/itsnotyoutoday/cmcp/sdks/go/fetch"
)

func init() { register("origin.json", runOrigin) }

func runOrigin(root string, raw []byte, rep *Report) {
	var f struct {
		Vectors []struct {
			Name                 string
			Origin               string
			GameHost             string `json:"game_host"`
			WelcomeOrigin        string `json:"welcome_origin"`
			Expect               string
			AllowedOrigins       []string `json:"allowed_origins"`
			DevAllowLoopbackHTTP bool     `json:"dev_allow_loopback_http"`
			ResolvesTo           []string `json:"resolves_to"`
		}
		Redirects []struct {
			Name, Origin, Location string
			Expect                 bool
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		rep.Fail("parse", "%v", err)
		return
	}
	for _, v := range f.Vectors {
		p := fetch.Policy{GameHost: v.GameHost, AllowedOrigins: map[string]bool{}, DevAllowLoopbackHTTP: v.DevAllowLoopbackHTTP, Announced: v.WelcomeOrigin,
			Resolve: func(string) []string { return v.ResolvesTo }}
		for _, o := range v.AllowedOrigins {
			p.AllowedOrigins[o] = true
		}
		_, err := p.CheckOrigin(fetch.Origin{Origin: v.Origin})
		got := "accept"
		if err != nil {
			got = err.(*fetch.Error).Reason
		}
		rep.Check(v.Name, got == v.Expect, "got %q want %q", got, v.Expect)
	}
	for _, r := range f.Redirects {
		rep.Check("redirect:"+r.Name, fetch.AllowRedirect(r.Origin, r.Location) == r.Expect, "wrong")
	}
}
