//go:build race

package hook

// raced says that the race detector is on, which makes everything ten to
// twenty times as slow.
const raced = true
