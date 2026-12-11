package agent

import (
	"os"
	"sort"
	"strings"
)

// Own all six pipe ends until the child is successfully created.
func makePipes() (files [6]*os.File, err error) {
	for i := 0; i < len(files); i += 2 {
		files[i], files[i+1], err = os.Pipe()
		if err != nil {
			for _, f := range files {
				if f != nil {
					_ = f.Close()
				}
			}
			return
		}
	}
	return
}

func childEnv(overlay map[string]string, insensitive bool) []string {
	env := os.Environ()
	if len(overlay) == 0 {
		return env
	}
	keyFor := func(s string) string {
		if insensitive {
			return strings.ToUpper(s)
		}
		return s
	}
	replacement := map[string]string{}
	for k := range overlay {
		replacement[keyFor(k)] = k
	}
	out := make([]string, 0, len(env)+len(overlay))
	for _, value := range env {
		name, _, _ := strings.Cut(value, "=")
		if _, overridden := replacement[keyFor(name)]; !overridden {
			out = append(out, value)
		}
	}
	for k, v := range overlay {
		out = append(out, k+"="+v)
	}
	if insensitive {
		sort.Slice(out, func(i, j int) bool { return strings.ToUpper(out[i]) < strings.ToUpper(out[j]) })
	}
	return out
}
