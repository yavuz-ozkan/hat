// Command codex is the stand-in Codex as a program: go build names it codex,
// so putting it on PATH is all a throwaway home needs.
package main

import "github.com/yavuz-ozkan/hat/internal/fakecodex"

func main() {
	fakecodex.Main()
}
