package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// Inline peer (spec 8.3): a tiny TCP endpoint that speaks just enough telnet/GMCP (IAC SB 201 ... IAC SE)
// to answer Cobra.Pack.Get with Cobra.Pack.Data chunks, so a client's inline path and the two inline
// faults can be tested. It is not a game server: no handshake gate, no other packages. It starts with
// IAC WILL 201 and answers every Cobra.Pack.Get it receives, whether or not the client declared CMCP.

const (
	iac      = 255
	sb       = 250
	se       = 240
	will     = 251
	gmcp     = 201
	chunkRaw = 12288
)

// encodeFrame builds IAC SB 201 <name SP json> IAC SE with 0xFF doubling.
func encodeFrame(name string, payload any) []byte {
	var body []byte
	body = append(body, name...)
	if payload != nil {
		body = append(body, ' ')
		body = append(body, jsonCompact(payload)...)
	}
	out := []byte{iac, sb, gmcp}
	for _, c := range body {
		out = append(out, c)
		if c == iac {
			out = append(out, iac)
		}
	}
	return append(out, iac, se)
}

// readFrames decodes GMCP frames from a telnet stream; other telnet commands are skipped.
func readFrames(r io.Reader, max int, handle func(name string, payload []byte)) error {
	br := bufio.NewReader(r)
	for {
		c, err := br.ReadByte()
		if err != nil {
			return err
		}
		if c != iac {
			continue
		}
		cmd, err := br.ReadByte()
		if err != nil {
			return err
		}
		switch cmd {
		case iac:
			continue
		case 251, 252, 253, 254: // WILL WONT DO DONT + option
			if _, err := br.ReadByte(); err != nil {
				return err
			}
		case sb:
			opt, err := br.ReadByte()
			if err != nil {
				return err
			}
			var body []byte
			over, bad := false, false
			for {
				c, err := br.ReadByte()
				if err != nil {
					return err
				}
				if c != iac {
					if len(body) < max {
						body = append(body, c)
					} else {
						over = true
					}
					continue
				}
				n, err := br.ReadByte()
				if err != nil {
					return err
				}
				if n == iac {
					if len(body) < max {
						body = append(body, iac)
					}
					continue
				}
				if n != se {
					bad = true // IAC inside subnegotiation: drop the frame
					break
				}
				break
			}
			if opt != gmcp || over || bad {
				continue
			}
			name, payload, _ := bytes.Cut(body, []byte{' '})
			handle(string(name), payload)
		}
	}
}

// inlineMessages returns the Cobra.Pack.Data payloads for one pack, with the faults applied.
// drop > 0 omits that part number (inline_chunks), corrupt flips one byte (inline_hash).
func inlineMessages(ref PackRef, data []byte, chunk, drop int, corrupt bool) []map[string]any {
	if chunk <= 0 || chunk > chunkRaw {
		chunk = chunkRaw
	}
	parts := (len(data) + chunk - 1) / chunk
	if parts == 0 {
		parts = 1
	}
	var out []map[string]any
	for i := 0; i < parts; i++ {
		lo, hi := i*chunk, (i+1)*chunk
		if hi > len(data) {
			hi = len(data)
		}
		raw := append([]byte{}, data[lo:hi]...)
		if corrupt && i == parts-1 && len(raw) > 0 {
			raw[len(raw)/2] ^= 0xff
		}
		if drop == i+1 {
			continue
		}
		out = append(out, map[string]any{"id": ref.ID, "version": ref.Version, "sha256": ref.SHA256, "part": i + 1, "parts": parts,
			"data": base64.StdEncoding.EncodeToString(raw)})
	}
	return out
}

type inlinePeer struct {
	s      *Server
	paceMS int
}

func (p *inlinePeer) serve(ctx context.Context, ln net.Listener) {
	go func() { <-ctx.Done(); ln.Close() }()
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go p.conn(ctx, c)
	}
}

func (p *inlinePeer) conn(ctx context.Context, c net.Conn) {
	defer c.Close()
	var wmu sync.Mutex
	send := func(b []byte) error {
		wmu.Lock()
		defer wmu.Unlock()
		c.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err := c.Write(b)
		return err
	}
	send([]byte{iac, will, gmcp})
	var busy bool
	var bmu sync.Mutex
	var cancel context.CancelFunc
	log := func(ev string, kv map[string]any) {
		kv["remote"] = c.RemoteAddr().String()
		p.s.log.event(ev, kv)
	}
	readFrames(c, 1<<20, func(name string, payload []byte) {
		switch name {
		case "Cobra.Pack.Cancel":
			bmu.Lock()
			if cancel != nil {
				cancel()
			}
			bmu.Unlock()
			log("inline_cancel", map[string]any{})
		case "Cobra.Pack.Get":
			var g struct{ ID, Version, SHA256 string }
			var raw map[string]string
			if json.Unmarshal(payload, &raw) != nil {
				return
			}
			g.ID, g.Version, g.SHA256 = raw["id"], raw["version"], raw["sha256"]
			fail := func(e string) {
				send(encodeFrame("Cobra.Pack.Fail", map[string]any{"id": g.ID, "sha256": g.SHA256, "err": e}))
				log("inline_fail", map[string]any{"id": g.ID, "err": e})
			}
			bmu.Lock()
			if busy {
				bmu.Unlock()
				fail("busy")
				return
			}
			bmu.Unlock()
			b := p.s.lookup(g.SHA256)
			if b == nil || !reSHA.MatchString(g.SHA256) {
				fail("not_found")
				return
			}
			if b.Size > maxInlinePack {
				fail("too_large")
				return
			}
			data, err := readBlob(b)
			if err != nil {
				fail("internal")
				return
			}
			ref := PackRef{ID: g.ID, Version: g.Version, SHA256: g.SHA256}
			drop, corrupt, chunk, pace := 0, false, chunkRaw, p.paceMS
			if f, ok := p.s.faults.First(mInlineChunks); ok {
				drop = int(f.num("drop", 2))
				chunk = int(f.num("chunk", 4096))
				pace = int(f.num("pace_ms", float64(pace)))
			}
			if f, ok := p.s.faults.First(mInlineHash); ok {
				corrupt = true
				chunk = int(f.num("chunk", float64(chunk)))
				pace = int(f.num("pace_ms", float64(pace)))
			}
			msgs := inlineMessages(ref, data, chunk, drop, corrupt)
			bctx, bcancel := context.WithCancel(ctx)
			bmu.Lock()
			busy, cancel = true, bcancel
			bmu.Unlock()
			log("inline_start", map[string]any{"id": g.ID, "parts": len(msgs), "drop": drop, "corrupt": corrupt})
			go func() {
				defer func() { bmu.Lock(); busy = false; bmu.Unlock(); bcancel() }()
				for _, m := range msgs {
					if !sleepCtx(bctx, time.Duration(pace)*time.Millisecond) {
						return
					}
					if send(encodeFrame("Cobra.Pack.Data", m)) != nil {
						return
					}
				}
				log("inline_done", map[string]any{"id": g.ID})
			}()
		}
	})
	if errors.Is(ctx.Err(), context.Canceled) {
		return
	}
}
