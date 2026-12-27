package main

import (
	orbel "github.com/orbelhq/go-framework/v3"

	"shop/bootstrap"
)

func main() { _ = orbel.Serve(bootstrap.API) }
