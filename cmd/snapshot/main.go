// Command snapshot draws a frame of the MYade window off screen, as a PNG,
// to check the interface without opening it.
package main

import (
	"flag"
	"fmt"
	"image/png"
	"os"

	"myade/internal/app"

	"github.com/egoist/mygo/ui"
)

func main() {
	out := flag.String("out", "snapshot.png", "the file to write")
	width := flag.Int("width", 1440, "the width of the frame, in DIPs")
	height := flag.Int("height", 900, "the height of the frame, in DIPs")
	scale := flag.Float64("scale", 1, "device pixels per DIP")
	flag.Parse()

	a := app.New()
	img := ui.Render(a.View, *width, *height, float32(*scale))
	f, err := os.Create(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(*out)
}
