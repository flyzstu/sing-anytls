package session

import (
	"bytes"
	"net"
	"testing"

	"github.com/anytls/sing-anytls/padding"
	"github.com/anytls/sing-anytls/util"
	"github.com/sagernet/sing/common/atomic"
	"github.com/sagernet/sing/common/logger"
)

func TestFramePoolBoundaries(t *testing.T) {
	for _, size := range []int{1, 255, 256, 257, 1024, 32768, 65528, 65535, 65536, 65537, 131070, 131071, 131072, 131073, 262145} {
		payload := make([]byte, size)
		for i := range payload {
			payload[i] = byte(i * 31)
		}
		conn := new(recordingConn)
		s := &Session{conn: conn}
		n, err := s.writeDataFrame(42, payload)
		if err != nil || n != size || len(conn.writes) != 1 {
			t.Fatalf("write %d: %d %v", size, n, err)
		}
		wire := conn.writes[0]
		for len(payload) > 0 {
			h := rawHeader(wire[:headerOverHeadSize])
			wire = wire[headerOverHeadSize:]
			chunk := min(len(payload), maxFrameDataLen)
			if h.Cmd() != cmdPSH || h.StreamID() != 42 || int(h.Length()) != chunk || !bytes.Equal(wire[:chunk], payload[:chunk]) {
				t.Fatalf("bad frame at size %d", size)
			}
			wire = wire[chunk:]
			payload = payload[chunk:]
		}
		if len(wire) != 0 {
			t.Fatalf("trailing data at size %d", size)
		}
	}
}

func TestBufferedSettingsMetadata(t *testing.T) {
	for _, metadata := range []string{util.Version, "", "custom"} {
		a, b := net.Pipe()
		var pad atomic.TypedValue[*padding.PaddingFactory]
		padding.UpdatePaddingScheme(padding.DefaultPaddingScheme, &pad)
		s := NewClientSession(a, &pad, logger.NOP())
		s.clientMetadata = metadata
		s.Run()
		_, err := s.OpenStream()
		if err != nil {
			t.Fatal(err)
		}
		s.connLock.Lock()
		data := bytes.Clone(s.buffer)
		s.connLock.Unlock()
		s.Close()
		b.Close()
		h := rawHeader(data[:headerOverHeadSize])
		end := headerOverHeadSize + int(h.Length())
		settings := util.StringMapFromBytes(data[headerOverHeadSize:end])
		value, ok := settings["client"]
		if !ok || value != metadata || settings["v"] != "2" || h.Cmd() != cmdSettings || data[end] != cmdSYN {
			t.Fatalf("unexpected settings: %v", settings)
		}
	}
}
