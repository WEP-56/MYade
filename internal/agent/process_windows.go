package agent

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

func extraPaths() []string {
	var paths []string
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		paths = append(paths, filepath.Join(local, "agy", "bin"))
	}
	if home := os.Getenv("USERPROFILE"); home != "" {
		paths = append(paths, filepath.Join(home, ".pi", "agent", "bin"))
	}
	for _, entry := range [][2]string{{"APPDATA", "npm"}, {"LOCALAPPDATA", `Programs\nodejs`}, {"LOCALAPPDATA", `pnpm`}, {"LOCALAPPDATA", `Volta\bin`}, {"USERPROFILE", `scoop\shims`}, {"USERPROFILE", `.local\bin`}} {
		if base := os.Getenv(entry[0]); base != "" {
			paths = append(paths, filepath.Join(base, entry[1]))
		}
	}
	return paths
}

var safeBatchArg = regexp.MustCompile(`^[a-zA-Z0-9_.:/-]+$`)

func windowsCommand(path string, args []string) (string, string, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe", ".com":
		return path, windows.ComposeCommandLine(append([]string{path}, args...)), nil
	case ".cmd", ".bat":
		// cmd.exe is only for batch shims. Never interpolate user prompts, MCP
		// configuration, workspace paths or arbitrary launch arguments into it.
		if strings.ContainsAny(path, "\"%\r\n") {
			return "", "", errors.New("批处理 shim 路径含 cmd.exe 展开字符，请使用原生 exe")
		}
		for _, a := range args {
			if !safeBatchArg.MatchString(a) {
				return "", "", errors.New("批处理启动参数不安全，请使用原生 exe")
			}
		}
		system, err := windows.GetSystemDirectory()
		if err != nil {
			return "", "", err
		}
		exe := filepath.Join(system, "cmd.exe")
		line := windows.ComposeCommandLine([]string{exe, "/d", "/v:off", "/s", "/c"}) + ` ""` + path + `"`
		if len(args) > 0 {
			line += " " + strings.Join(args, " ")
		}
		return exe, line + `"`, nil
	default:
		return "", "", fmt.Errorf("Windows 不支持此启动文件：%s", path)
	}
}

func spawn(config Config, args ...string) (_ *process, err error) {
	path, err := checkExecutable(config.Executable)
	if err != nil {
		return nil, err
	}
	// cmd.exe silently falls back to another directory for UNC working dirs.
	ext := strings.ToLower(filepath.Ext(path))
	if (ext == ".cmd" || ext == ".bat") && strings.HasPrefix(filepath.VolumeName(config.Cwd), `\\`) {
		return nil, errors.New("批处理 shim 不支持此工作目录，请使用原生 exe")
	}
	exe, line, err := windowsCommand(path, args)
	if err != nil {
		return nil, err
	}
	app, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return nil, err
	}
	cmd, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return nil, err
	}
	cwd, err := windows.UTF16PtrFromString(config.Cwd)
	if err != nil {
		return nil, err
	}
	files, err := makePipes()
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			for _, f := range files {
				_ = f.Close()
			}
		}
	}()
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = windows.CloseHandle(job)
		}
	}()
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return nil, err
	}
	handles := [3]windows.Handle{}
	self := windows.CurrentProcess()
	for i, n := range []int{0, 3, 5} {
		if err = windows.DuplicateHandle(self, windows.Handle(files[n].Fd()), self, &handles[i], 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
			return nil, err
		}
		defer windows.CloseHandle(handles[i])
	}
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	if err = attrs.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), unsafe.Sizeof(handles)); err != nil {
		return nil, err
	}
	var startup windows.StartupInfoEx
	startup.StartupInfo.Cb = uint32(unsafe.Sizeof(startup))
	startup.StartupInfo.Flags = windows.STARTF_USESTDHANDLES
	startup.StartupInfo.StdInput, startup.StartupInfo.StdOutput, startup.StartupInfo.StdErr = handles[0], handles[1], handles[2]
	startup.ProcThreadAttributeList = attrs.List()
	var envBlock *uint16
	var env []uint16
	if len(config.env) != 0 {
		env = utf16.Encode([]rune(strings.Join(childEnv(config.env, true), "\x00") + "\x00\x00"))
		envBlock = &env[0]
	}
	var child windows.ProcessInformation
	if err = windows.CreateProcess(app, cmd, nil, nil, true, windows.CREATE_NO_WINDOW|windows.CREATE_SUSPENDED|windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT, envBlock, cwd, &startup.StartupInfo, &child); err != nil {
		return nil, err
	}
	defer windows.CloseHandle(child.Thread)
	defer func() {
		if err != nil {
			_ = windows.TerminateProcess(child.Process, 1)
			_ = windows.CloseHandle(child.Process)
		}
	}()
	if err = windows.AssignProcessToJobObject(job, child.Process); err != nil {
		return nil, fmt.Errorf("无法监管 Windows agent 进程树: %w", err)
	}
	if _, err = windows.ResumeThread(child.Thread); err != nil {
		return nil, err
	}
	for _, i := range []int{0, 3, 5} {
		_ = files[i].Close()
	}
	var once sync.Once
	kill := func() { once.Do(func() { _ = windows.CloseHandle(job) }) }
	return &process{pid: int(child.ProcessId), in: files[1], out: files[2], stderr: files[4], kill: kill, wait: func() error {
		_, e := windows.WaitForSingleObject(child.Process, windows.INFINITE)
		defer windows.CloseHandle(child.Process)
		kill()
		if e != nil {
			return e
		}
		var code uint32
		if err := windows.GetExitCodeProcess(child.Process, &code); err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("进程退出码 %d", code)
		}
		return nil
	}}, nil
}
