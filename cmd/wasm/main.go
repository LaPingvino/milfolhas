//go:build js && wasm

// WASM entry point for the helipad page: the score image never leaves the
// browser. JS calls helipadOMR(Uint8Array of PNG/JPEG bytes) and gets a JSON
// string {result, abc} back; the page puts the ABC in an editable textarea
// (screen-reader friendly) before any braille-music conversion.
package main

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"syscall/js"

	"github.com/LaPingvino/milfolhas/omr"
)

func recognize(this js.Value, args []js.Value) any {
	if len(args) != 1 {
		return `{"error":"expected one Uint8Array argument"}`
	}
	buf := make([]byte, args[0].Length())
	js.CopyBytesToGo(buf, args[0])
	img, _, err := image.Decode(bytes.NewReader(buf))
	if err != nil {
		out, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(out)
	}
	res := omr.Recognize(img)
	out, _ := json.Marshal(map[string]any{"result": res, "abc": res.ABC()})
	return string(out)
}

func main() {
	js.Global().Set("helipadOMR", js.FuncOf(recognize))
	select {} // keep the Go runtime alive for page callbacks
}
