package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ImmersiveFusion/scenario-proto-go/decoder"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: scenario-demo <file.json | file.yaml | file.binpb>")
		os.Exit(2)
	}
	b, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	format := decoder.FormatBinary
	switch filepath.Ext(os.Args[1]) {
	case ".json":
		format = decoder.FormatJSON
	case ".yaml", ".yml":
		format = decoder.FormatYAML
	}

	p, err := decoder.DecodeBaselineStrict(b, format)
	if errors.Is(err, decoder.ErrRefused) {
		fmt.Fprintln(os.Stderr, "refused:", err)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	g := p.GetBaseline()
	digest, err := decoder.GraphDigest(g)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("accepted:", g.GetName())
	fmt.Printf("services: %d, calls: %d\n", len(g.GetServices()), len(g.GetCalls()))
	fmt.Println("graph digest:", digest)
}
