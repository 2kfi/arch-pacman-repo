package proxy

import (
	"golang.org/x/sync/singleflight"
)

type Coalescer struct {
	group singleflight.Group
}

func NewCoalescer() *Coalescer {
	return &Coalescer{}
}

// Do executes a function ensuring only one execution per key runs at a time.
// Concurrent calls for the same key will wait and receive the result of the original call.
func (c *Coalescer) Do(key string, fn func() (interface{}, error)) (interface{}, error) {
	val, err, _ := c.group.Do(key, fn)
	return val, err
}
