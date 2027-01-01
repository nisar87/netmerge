package engine

import (
	"net"
	"testing"
	"time"
)

// A burst of video packets (someone sharing a screen in a call) that arrives while the reader is busy must not be
// dropped by a small socket buffer. Linux caps the size at net.core.rmem_max, so this checks what fits there: the
// line sockets hold a burst of 150 full packets (the default Windows buffer holds about 50).
func TestALinesUDPSocketHoldsAVideoBurst(t *testing.T) {
	c, err := listenUDPOn("")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sizeUDPBuffers(c)
	tx, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: c.LocalAddr().(*net.UDPAddr).Port})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	pkt := make([]byte, 1200)
	const burst = 150
	for i := 0; i < burst; i++ {
		if _, err := tx.Write(pkt); err != nil {
			t.Fatal(err)
		}
	}
	got := 0
	buf := make([]byte, 2048)
	for {
		_ = c.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		if _, _, err := c.ReadFromUDP(buf); err != nil {
			break
		}
		got++
	}
	if got < burst {
		t.Fatalf("%d of %d packets of a burst arrived", got, burst)
	}
}
