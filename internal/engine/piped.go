package engine

import (
	"errors"
	"io"
	"os"
	"os/exec"
)

func exitCode(err error) (int, error) {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	if err != nil {
		return -1, err
	}
	return 0, nil
}

func startPiped(cmd *exec.Cmd, wrap func(*os.Process, io.Reader, func() (int, error)) process) (process, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		r.Close()
		w.Close()
		return nil, err
	}
	w.Close()
	return wrap(cmd.Process, r, func() (int, error) {
		code, err := exitCode(cmd.Wait())
		return code, err
	}), nil
}
