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
	"time"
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
			if err := json.UnmarshalRead(f, &h.cache); err != nil {
				f.Close()
				return [32]byte{}, fmt.Errorf("failed to read cache file: %w", err)
			}

			if err := f.Close(); err != nil {
				return [32]byte{}, fmt.Errorf("failed to close cache file: %w", err)
			}
		} else {
			h.cache = make(map[string]hashValue)
		}
	}

	filename = filepath.Clean(filename)

	// Read cache
	if cache, ok := h.cache[filename]; ok {
		stat, err := os.Stat(filename)
		if err != nil {
			return [32]byte{}, fmt.Errorf("failed to get mtime: %w", err)
		}
		if !stat.ModTime().After(cache.MTime) {
			return cache.Hash, nil
		}
	}

	// Cache miss, execute calculation
	f, err := os.Open(filename)
	if err != nil {
		return [32]byte{}, fmt.Errorf("failed to open file: %w", err)
	}

	hash := sha3.New256()
	if _, err := io.Copy(hash, f); err != nil {
		_ = f.Close()
		return [32]byte{}, fmt.Errorf("failed to calculate hash: %w", err)
	}

	stat, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return [32]byte{}, fmt.Errorf("failed to get mtime: %w", err)
	}

	if err := f.Close(); err != nil {
		return [32]byte{}, fmt.Errorf("failed to close file: %w", err)
	}

	value := hashValue{
		Hash:  [32]byte(hash.Sum(nil)),
		MTime: stat.ModTime(),
	}

	// Update cache
	h.cache[filename] = value
	f, err = os.Create(h.cacheFileName)
	if err != nil {
		return [32]byte(value.Hash), fmt.Errorf("failed to create cache file: %w", err)
	}

	if err := json.MarshalWrite(f, h.cache); err != nil {
		f.Close()
		return [32]byte(value.Hash), fmt.Errorf("failed to write cache file: %w", err)
	}

	if err := f.Close(); err != nil {
		return [32]byte(value.Hash), fmt.Errorf("failed to close cache file: %w", err)
	}

	return [32]byte(value.Hash), nil
}

type hashValue struct {
	Hash  [32]byte  `json:"hash"`
	MTime time.Time `json:"mtime"`
}

func (h hashValue) MarshalText() ([]byte, error) {
	value := make([]byte, hex.EncodedLen(len(h.Hash)))
	hex.Encode(value, h.Hash[:])
	return value, nil
}

func (h hashValue) UnmarshalText(b []byte) error {
	if hex.DecodedLen(len(b)) == len(h.Hash) {
		_, err := hex.Decode(h.Hash[:], b)
		return err
	}
	return fmt.Errorf("invalid hash length: %d", len(b))
}
