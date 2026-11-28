package exec

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

type JobServer struct {
	path string
	fd   *os.File
}

func NewJobServer() (*JobServer, error) {
	tmp := os.TempDir()
	path := filepath.Join(tmp, "jobserver-"+strconv.FormatUint(uint64(rand.Uint32()), 10))

	try := 0
	for {
		err := syscall.Mkfifo(path, 0o666)
		if err == nil {
			break
		}

		if os.IsExist(err) {
			if try++; try < 10000 {
				continue
			}
		}

		if os.IsNotExist(err) {
			if _, err := os.Stat(tmp); os.IsNotExist(err) {
				return nil, fmt.Errorf("temp dir %q not exist", tmp)
			}
		}

		return nil, fmt.Errorf("cannot make fifo: %w", err)
	}

	fd, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("failed to open created pipe: %w", err)
	}

	return &JobServer{path, fd}, nil
}

func (j *JobServer) Increase(token byte) error {
	_, err := j.fd.Write([]byte{token})
	return err
}

func (j *JobServer) Decrease() (token byte, err error) {
	var buffer [1]byte
	_, err = j.fd.Read(buffer[:])
	token = buffer[0]
	return
}

func (j *JobServer) Close() error {
	return os.Remove(j.path)
}
