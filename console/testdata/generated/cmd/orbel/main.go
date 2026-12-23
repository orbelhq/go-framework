// Command orbel runs the commands of the project.
package main

import (
	"os"

	"github.com/orbelhq/go-framework/v3/console"

	"shop/bootstrap"
)

func main() { os.Exit(console.Run(bootstrap.API, os.Args[1:])) }
