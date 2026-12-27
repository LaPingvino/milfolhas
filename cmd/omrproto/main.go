// omrproto: native CLI over the same omr package that ships as WASM.
// Usage: omrproto [-json] image.png|image.jpg
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"github.com/LaPingvino/milfolhas/omr"
)

func main() {
	asJSON := flag.Bool("json", false, "emit JSON instead of ABC")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: omrproto [-json] image")
		os.Exit(2)
	}
	f, err := os.Open(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	res := omr.Recognize(img)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", " ")
		_ = enc.Encode(res)
		return
	}
	fmt.Print(res.ABC())
	for _, w := range res.Warnings {
		fmt.Fprintf(os.Stderr, "warning: %s\n", w)
	}
	fmt.Fprintf(os.Stderr, "%d staves, %d notes, %d other symbols\n",
		len(res.Staves), len(res.Notes), len(res.Symbols))
}
