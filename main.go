package main

import (
	"os"

	"github.com/nimling/nimonstrate/nimonstrate"
)

func main() {
	os.Exit(nimonstrate.Run(os.Args[1:], os.Stdout, os.Stderr))
}
