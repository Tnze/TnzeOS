package exec

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// JobServer coordinates concurrent jobs through the GNU make FIFO jobserver
// protocol. A JobServer is either the owner that created the FIFO, or a client
// attached to a FIFO owned by a parent process such as GNU make.
type JobServer struct {
	path  string
	fd    *os.File
	owned bool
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

	return &JobServer{path: path, fd: fd, owned: true}, nil
}

// NewJobServerClient connects to an existing jobserver FIFO created by a
// parent process. Closing the client only closes its handle; the FIFO belongs
// to the parent and is left in place.
func NewJobServerClient(path string) (*JobServer, error) {
	fd, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to open jobserver fifo %q: %w", path, err)
	}
	return &JobServer{path: path, fd: fd}, nil
}

// JobServerFromEnv connects to the jobserver advertised by GNU make in
// MAKEFLAGS (--jobserver-auth=fifo:<path>). It returns (nil, nil) when the
// environment does not advertise a jobserver.
func JobServerFromEnv() (*JobServer, error) {
	path, ok, err := jobServerPath(os.Getenv("MAKEFLAGS"))
	if err != nil || !ok {
		return nil, err
	}
	return NewJobServerClient(path)
}

const jobServerAuthPrefix = "--jobserver-auth=fifo:"

func jobServerPath(makeflags string) (string, bool, error) {
	for field := range strings.FieldsSeq(makeflags) {
		if path, ok := strings.CutPrefix(field, jobServerAuthPrefix); ok {
			if path == "" {
				return "", false, errors.New("empty fifo path in MAKEFLAGS jobserver auth")
			}
			return path, true, nil
		}
		if strings.HasPrefix(field, "--jobserver-auth=") || strings.HasPrefix(field, "--jobserver-fds=") {
			return "", false, fmt.Errorf("unsupported jobserver auth %q in MAKEFLAGS: only fifo jobserver is supported", field)
		}
	}
	return "", false, nil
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
	err := j.fd.Close()
	if j.owned {
		err = errors.Join(err, os.Remove(j.path))
	}
	return err
}
