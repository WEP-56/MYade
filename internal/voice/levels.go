package voice

import "math"

// volume reports RMS in a useful speech range. A floor close to -58 dBFS
// filters digital silence and quiet preamp hiss before invoking Whisper.
func volume(frame []int16) float64 {
	if len(frame) == 0 {
		return 0
	}
	var energy float64
	for _, v := range frame {
		energy += float64(v) * float64(v)
	}
	rms := math.Sqrt(energy/float64(len(frame))) / 32768
	return min(1, max(0, (20*math.Log10(rms)+58)/48))
}

// Goertzel filters sample logarithmically spaced frequencies across the
// human voice. No simulated animation, timer or level-derived fake bands.
func spectrum(frame []int16) (levels [21]float64) {
	if len(frame) < 32 {
		return
	}
	for i := range levels {
		freq := 95 * math.Pow(6000.0/95, float64(i)/20)
		coeff := 2 * math.Cos(2*math.Pi*freq/sampleRate)
		var a, b float64
		for _, v := range frame {
			a, b = float64(v)+coeff*a-b, a
		}
		power := max(0, a*a+b*b-coeff*a*b)
		mag := 2 * math.Sqrt(power) / float64(len(frame)) / 32768
		levels[i] = min(1, max(0, (20*math.Log10(mag)+74)/60))
	}
	return
}
