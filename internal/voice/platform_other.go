//go:build !windows

package voice

import (
	"context"
	"errors"
)

func recordMicrophone(context.Context, <-chan struct{}, func(), func([]int16) error) error {
	return errors.New("此版本仅支持 Windows 语音输入")
}
func decodeLocal(context.Context, modelSpec, string, <-chan []int16) (string, error) {
	return "", errUnavailable
}
