//go:build windows

package main

import (
	"log"
	"os"

	"GoSwim/internal/cef"
	"GoSwim/internal/ui"
)

func main() {
	if code := cef.ExecuteProcess(); code >= 0 {
		os.Exit(code)
	}
	if err := ui.Run(); err != nil {
		log.Fatal(err)
	}
}
