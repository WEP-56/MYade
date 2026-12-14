// Package scenes chooses a local, time-appropriate backdrop without any
// account, network, location or persistent shuffle history.
package scenes

import (
	"compress/gzip"
	"embed"
	"hash/fnv"
	"io"
	"io/fs"
	"time"
)

const (
	Width     = 200
	Height    = 100
	Frames    = 45
	FrameTime = time.Second / 15
	Guide     = "misty-forest"
	Off       = "off"
)

type Scene struct {
	ID, Name       string
	period, season int
}

const (
	dawn = 1 << iota
	day
	dusk
	night
)
const (
	spring = 1 << iota
	summer
	autumn
	winter
)

// The ordered list is also used by the manual selector. Seasonal preferences
// bias the draw, they never make the normal pool empty.
var Catalog = []Scene{
	{"misty-forest", "雾中松林", dawn | day, spring | autumn},
	{"alpine-dawn", "雪山晨光", dawn | day, winter},
	{"jal-mahal", "水宫", dawn | day, 0},
	{"taj-dawn", "泰姬陵晨曦", dawn | day, 0},
	{"deep-reef", "深海珊瑚", day, summer},
	{"jungle-falls", "雨林瀑布", day, spring | summer},
	{"kyoto-dusk", "京都暮色", dusk, spring},
	{"ocean-sunset", "海上落日", dusk, summer},
	{"cloud-sea", "云海", dusk, autumn},
	{"lake-pichola", "皮丘拉湖", dusk, 0},
	{"prism-city", "棱彩之城", dusk, 0},
	{"varanasi-ghats", "瓦拉纳西河岸", dusk, 0},
	{"aurora-fjord", "极光峡湾", night, winter},
	{"tokyo-rain", "东京夜雨", night, spring | summer},
	{"desert-night", "沙漠星夜", night, summer | autumn},
	{"night-coast", "月夜海岸", night, 0},
	{"amer-fort", "琥珀堡", night, 0},
	{"gangaur-ghat", "湖畔石阶", night, 0},
	{"marine-drive", "滨海大道", night, 0},
	{"planet-scale", "行星尺度", 0, 0},
	{"salt-flat", "盐原", 0, 0},
	// These contain flashes in the upstream animation. Keep them in
	// the explicit picker, never in the automatic scene pools.
	{"storm-plains", "风暴平原（含闪电）", 0, 0},
	{"volcano-night", "火山之夜（含闪电）", 0, 0},
	{"snow-train", "雪夜列车", 0, 0},
	{"lantern-lake", "灯影湖", 0, 0},
	{"kite-festival", "风筝节", 0, 0},
	{"earthrise", "地出", 0, 0},
	{"saturn-rise", "土星升起", 0, 0},
}

func Name(id string) string {
	for _, v := range Catalog {
		if v.ID == id {
			return v.Name
		}
	}
	return ""
}

func periodAt(hour int) int {
	switch {
	case hour >= 5 && hour < 9:
		return dawn
	case hour >= 9 && hour < 17:
		return day
	case hour >= 17 && hour < 20:
		return dusk
	default:
		return night
	}
}

// Backdrops tuned for a lighter page differ from the atmospheric ones
// suited to a darker page. The shared group keeps every time slot viable.
func suited(id string, dark bool) bool {
	switch id {
	case "jal-mahal", "taj-dawn", "jungle-falls", "lake-pichola", "varanasi-ghats", "amer-fort", "gangaur-ghat", "kite-festival":
		return !dark
	case "deep-reef", "prism-city", "aurora-fjord", "tokyo-rain", "desert-night", "marine-drive", "earthrise", "saturn-rise", "planet-scale", "salt-flat":
		return dark
	}
	return true
}
func Select(pref string, now time.Time, dark bool) string {
	if pref == Off {
		return ""
	}
	if Name(pref) != "" {
		return pref
	}
	period := periodAt(now.Hour())
	season := 1 << ((int(now.Month()) + 9) % 12 / 3) // Mar–May = spring, Dec–Feb = winter
	// Share a draw across the entire local date + period, regardless of
	// restarts, window size, or appearance changes.
	h := fnv.New32a()
	_, _ = h.Write([]byte(now.Format("2006-01-02")))
	_, _ = h.Write([]byte{byte(period)})
	seed := h.Sum32()
	if seed%10 == 0 {
		switch {
		case period == night && (now.Month() == time.February || now.Month() == time.September || now.Month() == time.October || now.Day() == 1):
			return "lantern-lake"
		case period == night && season == winter:
			return "snow-train"
		case period == day && season == winter && !dark:
			return "kite-festival"
		case period == dawn && dark:
			return "salt-flat"
		case period == night && dark && (now.Hour() >= 22 || now.Hour() < 5):
			return [...]string{"earthrise", "saturn-rise", "planet-scale"}[seed/10%3]
		}
	}
	var pool, fallback []string
	for _, v := range Catalog {
		if v.period&period == 0 {
			continue
		}
		n := 1
		if v.season&season != 0 {
			n += 3
		}
		if period == day && v.period == day {
			n += 3
		}
		for range n {
			fallback = append(fallback, v.ID)
			if suited(v.ID, dark) {
				pool = append(pool, v.ID)
			}
		}
	}
	if len(pool) == 0 {
		pool = fallback
	}
	return pool[int(seed/10)%len(pool)]
}

//go:embed art/*.gz
var art embed.FS

//go:embed LICENSE-ascii.rest
var License string

// Clip is owned by the mounted scene. No global bitmap/frame cache is held
// after leaving the page. Cell high bits select dot size; low six select ink.
type Clip struct {
	Palette [64][3]byte
	Cells   []byte
}

func Load(id string) (*Clip, error) {
	if Name(id) == "" {
		return nil, fs.ErrNotExist
	}
	file, err := art.Open("art/" + id + ".gz")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	z, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	const header = 64 * 3
	raw := make([]byte, header+Width*Height*Frames)
	_, err = io.ReadFull(z, raw)
	if err != nil {
		return nil, err
	}
	var trailing [1]byte
	if _, err = z.Read(trailing[:]); err != io.EOF {
		return nil, gzip.ErrChecksum
	}
	c := &Clip{Cells: raw[header:]}
	for i := range c.Palette {
		copy(c.Palette[i][:], raw[i*3:i*3+3])
	}
	for i := Width * Height; i < len(c.Cells); i++ {
		c.Cells[i] ^= c.Cells[i-Width*Height]
	}
	return c, nil
}
