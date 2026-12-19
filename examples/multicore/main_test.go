package main

import (
	"sync/atomic"
	"testing"
)

func TestJoinBeforePanic(t *testing.T) {
	d := make(dispatcher, 1)
	var active atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	func() {
		defer func() {
			if recover() != "worker" || active.Load() != 0 || len(d) != 0 {
				t.Fatal("dispatch did not join")
			}
		}()
		d.dispatch(2, func(i int) {
			active.Add(1)
			defer active.Add(-1)
			if i == 0 {
				close(started)
				<-release
				return
			}
			<-started
			close(release)
			panic("worker")
		})
	}()
	d.dispatch(1, func(int) {})
}
