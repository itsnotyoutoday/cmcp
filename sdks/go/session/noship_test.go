package session

import (
	"testing"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

func TestNoShipState(t *testing.T) {
	c := ready(t, Config{Name: "t", Version: "1", Kind: "headless"})
	if c.Aboard() || c.UI().Aboard() {
		t.Fatal("not aboard before any ship message")
	}
	recv(c, t0, msg.PkgConsole, console(1, "s", 1, "operations", []string{"hatch.toggle"}))
	if !c.Aboard() || !c.UI().Aboard() {
		t.Fatal("aboard after a console")
	}
	recv(c, t0, msg.PkgConsole, msg.Console{Rev: 2, Ship: msg.ShipInfo{ID: "none", Name: "No ship", Epoch: 2}, Reason: "unmanned", Subscribe: []msg.SubSpec{}, Commands: []string{}})
	if c.Aboard() || c.UI().Aboard() || c.UI().HaveShip {
		t.Fatal("the sentinel ends being aboard")
	}
	if _, err := c.Command(t0, "hatch.toggle", nil); err != ErrNotAboard {
		t.Fatal(err)
	}
	// a late message of the retired ship is ignored
	recv(c, t0, msg.PkgContext, msg.Context{Rev: 3, Ship: msg.ContextShip{ID: "s", Epoch: 1}, Op: "push", Context: &msg.ContextEntry{Key: "room:shiproom", Ctx: 1, Kind: "room", ID: "shiproom", Screen: "std.shiproom"}})
	if c.Aboard() || len(c.UI().Stack) != 0 {
		t.Fatal("retired ship must be ignored")
	}
}
