package main

import (
	"os"

	"github.com/PerrinYong/jops-for-jenkins/tools/jops/cli"
)

var version = "dev"

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, version))
}
