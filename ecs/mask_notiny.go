//go:build !forge_tiny

package ecs

// maskTotalBits for 256 bit ECS.
const maskTotalBits = mask256TotalBits

// bitMask for 256 bit ECS.
type bitMask = bitMask256

// newMask constructor for 256 bit ECS.
var newMask = newMask256

func (b *bitMask256) word(i int) uint64 { return b.bits[i] }
