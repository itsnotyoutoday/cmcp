package session

import (
	"testing"
	"time"

	"github.com/itsnotyoutoday/cmcp/sdks/go/msg"
)

func TestCloseContext(t *testing.T) {
	c := NewClient(Config{Name: "t", Version: "1", Kind: "tui"})
	if _, err := c.CloseContext(t0, ""); err != ErrNoActiveContext {
		t.Fatal(err)
	}
	c.m.OnContext(&msg.Context{Rev: 1, Ship: msg.ContextShip{ID: "s", Epoch: 1}, Op: "push", Context: &msg.ContextEntry{Key: "event:boarding", Ctx: 3, Kind: "event", ID: "boarding", Screen: "std.command"}}, t0)
	id, err := c.CloseContext(t0, "")
	if err != nil || id == 0 {
		t.Fatal(id, err)
	}
	var sent *msg.ContextClose
	for _, f := range c.Drain().Frames {
		if f.Package == msg.PkgContextClose {
			v := f.Payload.(msg.ContextClose)
			sent = &v
		}
	}
	if sent == nil || sent.Key != "event:boarding" || sent.Ctx != 3 || sent.Reason != "user" || sent.ID != id {
		t.Fatal(sent)
	}
	c.mu.Lock()
	c.onReply(t0.Add(100e6), &msg.Reply{ID: id, Err: "not_permitted", Hint: "Hold position"})
	c.mu.Unlock()
	if n := c.Notice(t0.Add(200e6)); n == nil || n.Text != "Hold position" {
		t.Fatal(n)
	}
	if c.m.ActiveEntry() == nil {
		t.Fatal("the context must stay")
	}
	id2, _ := c.CloseContext(t0.Add(time.Second), "client")
	if _, err := c.CloseContext(t0.Add(1100e6), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CloseContext(t0.Add(1200e6), ""); err != ErrCloseThrottled {
		t.Fatal(err)
	}
	c.Tick(t0.Add(7 * time.Second))
	if n := c.Notice(t0.Add(7 * time.Second)); n == nil || n.Text != "no answer" {
		t.Fatal(n, id2)
	}
}
