// Command standin is the stand-in Codex as a program. Build it under the name
// hat looks for, and put that folder on PATH:
//
//	go build -o codex ./internal/fakecodex/standin
package main

import "github.com/yavuz-ozkan/hat/internal/fakecodex"

func main() {
	fakecodex.Main()
}
