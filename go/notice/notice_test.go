package notice

import (
	"testing"
	"time"
)

var t0 = time.Unix(1000, 0)

func TestStickyAndInPlace(t *testing.T) {
	var q Queue
	q.Post(t0, Notice{ID: "d", Kind: Download, State: Active, Text: "Downloading a", Progress: &Progress{Done: 1, Total: 10}})
	q.Post(t0.Add(time.Second), Notice{ID: "d", Kind: Download, State: Active, Text: "Downloading a", Progress: &Progress{Done: 5, Total: 10}})
	if got := q.Text(t0.Add(time.Hour)); got != "Downloading a 50%" {
		t.Fatal(got)
	}
	q.Post(t0.Add(2*time.Hour), Notice{ID: "d", Kind: Download, State: Done, Text: "Downloaded a"})
	if q.Current(t0.Add(2*time.Hour+DoneTTL)) != nil {
		t.Fatal("done should expire")
	}
}
