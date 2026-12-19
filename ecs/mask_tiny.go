//go:build forge_tiny

package ecs

// maskTotalBits for 64 bit tiny ECS.
const maskTotalBits = mask64TotalBits

// bitMask for 64 bit tiny ECS.
type bitMask = bitMask64

// newMask constructor for 64 bit tiny ECS.
var newMask = newMask64

func (b *bitMask64) word(_ int) uint64 { return b.bits }
