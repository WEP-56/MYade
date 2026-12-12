//go:build !windows

package agent

import (
	"os/exec"
)

func extraPaths() []string { return nil }
func spawn(config Config, args ...string) (*process, error) {
	path, err := checkExecutable(config.Executable)
	if err != nil {
		return nil, err
	}
	files, err := makePipes()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = config.Cwd
	cmd.Env = childEnv(config.env, false)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = files[0], files[3], files[5]
	if err := cmd.Start(); err != nil {
		for _, f := range files {
			_ = f.Close()
		}
		return nil, err
	}
	for _, i := range []int{0, 3, 5} {
		_ = files[i].Close()
	}
	return &process{pid: cmd.Process.Pid, in: files[1], out: files[2], stderr: files[4], kill: func() { _ = cmd.Process.Kill() }, wait: cmd.Wait}, nil
}
