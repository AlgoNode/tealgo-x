package test

import (
	"crypto/sha512"
	"encoding/binary"
	"slices"
)

// UpgradeDigest is what package upgrade wants to be announced for two programs.
// The last three numbers are zero if the update leaves pages and schema alone.
func UpgradeDigest(approval, clear []byte, extraPages, globalInts, globalBytes uint64) [32]byte {
	pages := slices.Collect(slices.Chunk(approval, 4096))
	data := binary.BigEndian.AppendUint64(nil, uint64(len(pages)))
	for page := range slices.Values(slices.AppendSeq(pages, slices.Chunk(clear, 4096))) {
		hash := sha512.Sum512_256(page)
		data = append(data, hash[:]...)
	}
	for _, n := range []uint64{extraPages, globalInts, globalBytes} {
		data = binary.BigEndian.AppendUint64(data, n)
	}
	return sha512.Sum512_256(data)
}
