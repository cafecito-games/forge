//go:build !forge_debug

package ecs

const isDebug = false

func (s *storage) checkHasComponent(_ Entity, _ ID) {}

func (c *cursor) checkQueryNext() {}
func (c *cursor) checkQueryGet()  {}
