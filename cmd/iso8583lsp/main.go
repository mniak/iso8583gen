package main

import (
	"fmt"
	"os"

	"github.com/mniak/iso8583gen/lsp"
)

func main() {
	if err := lsp.Serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
