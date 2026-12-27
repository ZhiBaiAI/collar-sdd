package main

import (
	"os"

	"github.com/ZhiBaiAI/collar-sdd"
)

func main() { os.Exit(collar.Run(os.Args[1:])) }
