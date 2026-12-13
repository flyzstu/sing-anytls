package session

import (
	"encoding/binary"
	"math/bits"
	"sync"
)

// Buckets cover payloads from 256 B to 128 KiB, plus the headers needed
// to encode them. Larger writes remain one-shot allocations.
var framePools [10]sync.Pool

type frameBuffer struct {
	data []byte
	pool *sync.Pool
}

func getFrameBuffer(payload int) *frameBuffer {
	bucket := max(0, bits.Len(uint(payload-1))-8)
	var pool *sync.Pool
	size := payload
	if bucket < len(framePools) {
		pool = &framePools[bucket]
		if cached := pool.Get(); cached != nil {
			return cached.(*frameBuffer)
		}
		size = 256 << bucket
	}
	frames := 1 + (size-1)/maxFrameDataLen
	return &frameBuffer{data: make([]byte, size+frames*headerOverHeadSize), pool: pool}
}

func (b *frameBuffer) release() {
	if b.pool != nil {
		b.pool.Put(b)
	}
}

func encodeFrame(dst []byte, cmd byte, sid uint32, data []byte) int {
	dst[0] = cmd
	binary.BigEndian.PutUint32(dst[1:5], sid)
	binary.BigEndian.PutUint16(dst[5:7], uint16(len(data)))
	return headerOverHeadSize + copy(dst[headerOverHeadSize:], data)
}
