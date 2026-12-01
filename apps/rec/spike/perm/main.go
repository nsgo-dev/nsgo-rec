//go:build darwin

// Command perm reports whether this process may capture the screen, and asks once with -request.
package main

import (
	"flag"
	"fmt"

	"github.com/ebitengine/purego"
)

func main() {
	request := flag.Bool("request", false, "call CGRequestScreenCaptureAccess once when not granted")
	flag.Parse()
	cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW)
	if err != nil {
		panic(err)
	}
	var preflight, ask func() bool
	purego.RegisterLibFunc(&preflight, cg, "CGPreflightScreenCaptureAccess")
	purego.RegisterLibFunc(&ask, cg, "CGRequestScreenCaptureAccess")
	granted := preflight()
	fmt.Println("CGPreflightScreenCaptureAccess:", granted)
	if !granted && *request {
		fmt.Println("CGRequestScreenCaptureAccess:", ask())
	}
}
