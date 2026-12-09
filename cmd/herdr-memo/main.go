package main

import (
	"fmt"
	"io"
	"os"
)

const usage = `usage: herdr-memo <command> [arguments]

commands:
  help    show this help
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "herdr-memo: unknown command %q\n\n%s", args[0], usage)
	return 2
}
