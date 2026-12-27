//go:build !unix

package watch

// Lock does nothing on systems without flock; run one watcher per checkout yourself.
func Lock(path string) (release func(), err error) { return func() {}, nil }
