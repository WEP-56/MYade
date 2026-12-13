package app

import (
	"image"
	"image/color"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"myade/internal/icons"
)

// Original pixel cells. Columns hold poses, rows hold campers. The sheet
// is built once on first visit; drawing a frame never allocates a bitmap.
const (
	campRest = iota
	campBlink
	campWave
	campTapLeft
	campTapRight
	campPoses
)
const campTile = 28

var campRows = map[icons.AgentKey]int{
	icons.AgentCodex: 0, icons.AgentClaude: 1, icons.AgentPi: 2,
	icons.AgentOpenCode: 3, icons.AgentAntigravity: 4,
}

var campSheet = sync.OnceValue(func() *ui.Bitmap {
	sheet := image.NewRGBA(image.Rect(0, 0, campTile*campPoses, campTile*len(campRows)))
	for key, row := range campRows {
		for pose := range campPoses {
			cell := image.Rect(0, 0, campTile, campTile).Add(image.Pt(pose*campTile, row*campTile))
			drawCamper(sheet.SubImage(cell).(*image.RGBA), key, pose)
		}
	}
	return ui.NewBitmap(sheet).Pixelated()
})

var campInk = map[byte]uint32{
	'#': 0x181932, 's': 0x343558, 'S': 0x596184, 'g': 0x9fadc9, 'w': 0xfff8e0,
	'b': 0x3944ac, 'B': 0x6472ef, 'l': 0xabc6ff, 'C': 0x68f4ff, 'c': 0x369bd9,
	'r': 0xaf3341, 'R': 0xed5147, 'o': 0xff8651, 'y': 0xffc249, 'Y': 0xffed99,
	'm': 0x4bd0a5, 'M': 0xb0ffb4, 'p': 0xfb92bb, 'P': 0xa16bef,
}

func drawCamper(img *image.RGBA, key icons.AgentKey, pose int) {
	// A dot leaves the previous layer visible. Right-hand details use
	// the same cells reflected about the character's center.
	stamp := func(x, y int, rows string, mirror bool) {
		for dy, row := range strings.Split(rows, "/") {
			for i := 0; i < len(row); i++ {
				if row[i] == '.' {
					continue
				}
				px := x + i
				if mirror {
					px = campTile - 1 - px
				}
				c := campInk[row[i]]
				img.SetRGBA(img.Rect.Min.X+px, img.Rect.Min.Y+y+dy, color.RGBA{byte(c >> 16), byte(c >> 8), byte(c), 255})
			}
		}
	}
	put := func(x, y int, rows string) { stamp(x, y, rows, false) }
	pair := func(x, y int, rows string) { stamp(x, y, rows, false); stamp(x, y, rows, true) }
	wave := pose == campWave
	typing := pose >= campTapLeft
	eye := func(x, y int, ink string) {
		if pose == campBlink {
			put(x, y+1, ink+ink)
			return
		}
		if wave {
			put(x-1, y, "."+ink+"./"+ink+"."+ink)
			return
		}
		put(x, y, ink+ink+"/"+ink+ink+"/"+ink+ink)
	}
	switch key {
	case icons.AgentCodex:
		// Indigo explorer: radio antenna, ceramic headphones, cyan visor.
		pair(8, 22, ".####/#llBb#/#bbb#/.###")
		put(8, 16, ".##########./#lBBBBBBBBb#/#BBwwwwwwBb#/#BbwCccwbb#/#bbwwwwwwbb#/.##########")
		put(12, 2, ".##./#YY#/#oo#/.##./.##")
		pair(5, 6, "..#######/.#wllllll/#lBBBBBBB/#lBBbbbbb/#Bb######/#Bb#sssss/#Bb#sssss/#Bb#sssss/#Bb#sssss/#Bb######/.#Bbbbbbb/..#######")
		pair(3, 10, ".##/#Bl#/#bb#/#bb#/#bb#/.##")
		eye(10, 11, "C")
		eye(16, 11, "C")
		put(4, 17, ".##/#lB#/#Bb#/#bb#/.##")
		if wave {
			put(20, 12, "...##/..#CC#/..#lB#/.#BB#/#Bb#/#b#")
		} else {
			put(20, 17, ".##/#lB#/#Bb#/#bb#/.##")
		}
	case icons.AgentClaude:
		// A little shore crab, with two independently raised pincers.
		pair(5, 20, "..####/.#oo#r#/#r##.##/##..#o#/....##")
		pair(6, 9, "..####/.#YooR###/#Yooooooo/#oooooooY/#oooooooY/#oooooooY/#oooooooY/#oooppooo/#RooppYYo/#RoYYYYYY/.#Roooooo/..#RRRRRR/...######")
		eye(9, 12, "#")
		eye(17, 12, "#")
		put(12, 16, "#..#/.##")
		for _, right := range []bool{false, true} {
			y := 11
			if wave || typing && right == (pose == campTapRight) {
				y -= 3
			}
			stamp(0, y, ".##..##/#Yo##o#/#oo##R#/#RoooR#/.#RRR#/..#oo##/...#RRo#/....###", right)
		}
	case icons.AgentPi:
		// Red-crested lake woodpecker with a scarf and folded blue wing.
		pair(9, 22, ".###/#yy#/#oo#/####")
		put(5, 2, "...#####/..#RRRo#..###/.#RRoooo##RR#/#RRooRRRRRR#/..#RRRRRRR#/..###########/.#ssSSSSsssss#/#ssSSsssssssss#/#ssssswwwwwwss#/#sssswwwwwwwws#/#sssswwwwwwwww#/#sssswwwwwwwww#/.#ssswwwYwwwww#/..#sswwwwwwww#/..#RRRRRRRRR#/..#ooooooooo#/..#sswwwwwww#/..#sswwwwwww#/..#ssswwwwww#/..#sssswwww#/...########")
		put(19, 12, ".###/#YYY###/#yyyyyy#/#oooo##/.####")
		eye(15, 11, "#")
		if wave {
			put(1, 12, "####/#llB##/#lBBBB##/.#BBBBBB#/.#bbbbbB#./..######")
		} else {
			put(3, 16, "....####/...#clBB#/..#cBBBb#/.#cBBbb#/#cBBBb#/#bbbb#/#####")
		}
		put(3, 20, "..###/.#Bs#/#ss#/###")
	case icons.AgentOpenCode:
		// Charcoal workstation with phosphor screen, keys and a wind-up dial.
		pair(8, 22, ".###./#ggS#/#ss#/####")
		pair(6, 6, ".#######/#ggggggg/#gSSSSSS/#gS#####/#gS#ssss/#gS#ssss/#gS#ssss/#gS#ssss/#gS#ssss/#gS#####/#gSSSSSS/#Sssssss/.#######")
		put(8, 4, ".###/#gS#")
		put(16, 16, "mMy")
		put(8, 19, "#SSgSSgSSgS#/#ssSSSSsss#/.#sssssss#/..#######")
		eye(11, 10, "M")
		eye(16, 10, "M")
		put(5, 18, ".##/#gS#/#SS#/.##")
		if wave {
			put(20, 12, "...##/..#gg#/..#SS#/.#SS#/#ss#/#s#")
		} else {
			put(20, 18, ".##/#gS#/#SS#/.##")
		}
	case icons.AgentAntigravity:
		// Rainbow glider. Open wings show their warm leading edge.
		wingY := 9
		if wave || pose == campTapLeft {
			wingY = 6
		}
		pair(0, wingY, "###/#ww###/#wppoo##/#woyyyyy#/.#wYmmmCC#/.#wmCCCCc#/..#wccBB#/.#wBBBP#/.#PPPp#/..####")
		pair(9, 22, ".####/#lCC#/#cB#/.##")
		put(9, 16, ".########/#cCwwwwwC#/#CCwYYwwl#/#lcwYYwwc#/#BcwwwwwB#/.#BcCCcB#/..######")
		pair(6, 5, "##....##/#w##.#C#/#Ccw#Cw#/.#cCwwww/.#wwwwww/#wCCwwww/#wCwwwww/#wwwwwww/#wwwwwww/#wppwwww/.#ppwwww/..#CCCCC/...#####")
		eye(10, 11, "b")
		eye(16, 11, "b")
		put(13, 14, "bb")
	}
	if typing {
		// Alternate visible hands and screen light, not just a bobbing emoji.
		stamp(6, 18, ".##/#YY#/#oo#/.##", pose == campTapRight)
		put(8, 19, ".##########/#gSSSSSSSSg#/#SSSSSSSSSS#/#SSSSCCSSSS#/#SSSSSSSSSS#/#ssssssssss#/############")
		if pose == campTapRight {
			put(13, 22, "ww")
		}
	}
}
