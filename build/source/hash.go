package source

import (
	"crypto/sha3"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// We keep tracking source code tarballs' hash,
// but it is too slow to calculate hashes everytime.
//
// So we cache the hash for every tarball until their "mtime" changed

type hashCache struct {
	cacheFileName string
	cache         map[string]hashValue
}

func (h *hashCache) Get(filename string) ([32]byte, error) {
	if h.cache == nil {
		f, err := os.Open(h.cacheFileName)
		if !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return [32]byte{}, fmt.Errorf("failed to open cache file: %w", err)
			}

			h.cache = make(map[string]hashValue)
			if err := json.UnmarshalRead(f, h.cache); err != nil {
				f.Close()
				return [32]byte{}, fmt.Errorf("failed to read cache file: %w", err)
			}

			if err := f.Close(); err != nil {
				return [32]byte{}, fmt.Errorf("failed to close cache file: %w", err)
			}
		}
	}

	filename = filepath.Clean(filename)

	// Read cache
	if cache, ok := h.cache[filename]; ok {
		return cache, nil
	}

	// Cache miss, execute calculation
	f, err := os.Open(filename)
	if err != nil {
		return [32]byte{}, fmt.Errorf("failed to open file: %w", err)
	}

	hash := sha3.New256()
	if _, err := io.Copy(hash, f); err != nil {
		f.Close()
		return [32]byte{}, fmt.Errorf("failed to calculate hash: %w", err)
	}

	if err := f.Close(); err != nil {
		return [32]byte{}, fmt.Errorf("failed to close file: %w", err)
	}

	value := hashValue(hash.Sum(nil))

	// Update cache
	h.cache[filename] = value
	f, err = os.Create(h.cacheFileName)
	if err != nil {
		return [32]byte(value), fmt.Errorf("failed to create cache file: %w", err)
	}

	if err := json.MarshalWrite(f, h.cache); err != nil {
		f.Close()
		return [32]byte(value), fmt.Errorf("failed to write cache file: %w", err)
	}

	if err := f.Close(); err != nil {
		return [32]byte(value), fmt.Errorf("failed to close cache file: %w", err)
	}

	return [32]byte(value), nil
}

type hashValue [32]byte

func (h hashValue) MarshalText() ([]byte, error) {
	value := make([]byte, hex.EncodedLen(len(h)))
	hex.Encode(value, h[:])
	return value, nil
}

func (h hashValue) UnmarshalText(b []byte) error {
	if hex.DecodedLen(len(b)) == len(h) {
		_, err := hex.Decode(h[:], b)
		return err
	}
	return fmt.Errorf("invalid hash length: %d", len(b))
}
