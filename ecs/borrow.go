//go:build !forge_debug

package ecs

type tableRevision struct{}

func (*tableRevision) invalidate() {}

// Borrow holds a temporary component pointer. With forge_debug, Get checks
// for invalidation. In ordinary builds it simply returns the original pointer.
type Borrow[T any] struct{ ptr *T }

func borrow[T any](_ *World, _ Entity, _ ID, ptr *T) Borrow[T] {
	return Borrow[T]{ptr: ptr}
}

// Get returns the borrowed pointer or nil for a missing component.
// Re-borrow after structural changes. Raw pointer uses bypass diagnostics.
func (b Borrow[T]) Get() *T { return b.ptr }
