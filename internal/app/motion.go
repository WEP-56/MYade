package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The springs of the design: short, a little bouncy, never sluggish.
var (
	// bouncy is the spring of the panes and of what opens.
	bouncy = ui.Animation{Spring: ui.SpringOptions{Stiffness: 460, Damping: 28, Mass: 0.72}}
	// press is the spring of a button's hover and press.
	press = ui.Animation{Spring: ui.SpringOptions{Stiffness: 520, Damping: 28, Mass: 0.55}}
	// glide is the spring of what slides between places.
	glide = ui.Animation{Spring: ui.SpringOptions{Stiffness: 520, Damping: 34, Mass: 0.65}}
	// twist is the spring of the settings cog.
	twist = ui.Animation{Spring: ui.SpringOptions{Stiffness: 420, Damping: 24, Mass: 1}}
	// cardLift is the spring of a card lifting under the pointer.
	cardLift = ui.Animation{Spring: ui.SpringOptions{Stiffness: 520, Damping: 28, Mass: 1}}
	// chatSpring is the curve the chat column takes when the workspace
	// opens or closes: it overshoots a little, as cubic-bezier(0.34, 1.22,
	// 0.64, 1) does.
	chatSpring = ui.Animation{Duration: 380 * time.Millisecond, Ease: ui.CubicBezier(0.34, 1.22, 0.64, 1)}
	// fade is the short fade of what appears and goes.
	fade = ui.Animation{Duration: 130 * time.Millisecond, Ease: ui.EaseOut}
)
