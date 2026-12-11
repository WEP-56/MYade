package agent

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestOwnedWindowsProcessTree(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// Both descendants are inert copies of this test binary, not system services.
	if os.Getenv("MYADE_JOB_FIXTURE") == "1" {
		child := exec.Command(exe, "-test.run=^TestOwnedWindowsProcessTree$")
		child.Env = append(os.Environ(), "MYADE_JOB_FIXTURE=2")
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		fmt.Println(child.Process.Pid)
		_, _ = bufio.NewReader(os.Stdin).ReadByte()
		return
	}
	if os.Getenv("MYADE_JOB_FIXTURE") == "2" {
		time.Sleep(30 * time.Second)
		return
	}
	p, err := spawn(Config{Executable: exe, Cwd: t.TempDir(), env: map[string]string{"MYADE_JOB_FIXTURE": "1"}}, "-test.run=^TestOwnedWindowsProcessTree$")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { p.kill(); _ = p.in.Close(); _ = p.out.Close(); _ = p.stderr.Close(); _ = p.wait() }()
	pid := make(chan uint32, 1)
	go func() {
		line, _ := bufio.NewReader(p.out).ReadString('\n')
		id, _ := strconv.ParseUint(strings.TrimSpace(line), 10, 32)
		pid <- uint32(id)
	}()
	select {
	case id := <-pid:
		if id == 0 {
			t.Fatal("fixture did not report descendant pid")
		}
		child, err := windows.OpenProcess(windows.SYNCHRONIZE, false, id)
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(child)
		p.kill()
		status, err := windows.WaitForSingleObject(child, 5000)
		if err != nil || status != windows.WAIT_OBJECT_0 {
			t.Fatalf("descendant %s survived job close: %d %v", strconv.Itoa(int(id)), status, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fixture timeout")
	}
}
