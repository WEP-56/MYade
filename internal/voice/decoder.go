package voice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"os/exec"
	"strings"
	"unicode"
	"unicode/utf8"
)

func verify(ctx context.Context, src io.Reader, spec modelSpec) error {
	h := sha256.New()
	var total int64
	block := make([]byte, 128*1024)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, err := src.Read(block)
		total += int64(n)
		if total > spec.Size {
			return errInvalidModel
		}
		h.Write(block[:n])
		if err == io.EOF {
			break
		}
		if err != nil {
			return errInvalidModel
		}
	}
	if total != spec.Size || hex.EncodeToString(h.Sum(nil)) != spec.digest {
		return errInvalidModel
	}
	return nil
}

type boundedOutput struct{ data bytes.Buffer }

func (out *boundedOutput) Write(p []byte) (int, error) {
	if out.data.Len()+len(p) > 64*1024 {
		return 0, errTranscribe
	}
	return out.data.Write(p)
}

func runDecoder(ctx context.Context, cmd *exec.Cmd, pcm <-chan []int16) (string, error) {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", errTranscribe
	}
	defer stdin.Close()
	var out boundedOutput
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errUnavailable
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	var samples []int16
	select {
	case <-ctx.Done():
		stdin.Close()
		<-ended
		return "", ctx.Err()
	case <-ended:
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errTranscribe
	case samples = <-pcm:
	}
	err = binary.Write(stdin, binary.LittleEndian, samples)
	stdin.Close()
	waitErr := <-ended
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil || waitErr != nil {
		return "", errTranscribe
	}
	transcript := strings.TrimSpace(out.data.String())
	if transcript == "" {
		return "", errNoSpeech
	}
	if !utf8.ValidString(transcript) || strings.IndexFunc(transcript, unicode.IsControl) >= 0 {
		return "", errTranscribe
	}
	return transcript, nil
}
