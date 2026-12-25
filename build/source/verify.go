package source

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"
)

func verifyHash(path, want string) (algo string, ok bool, err error) {
	if want == "" {
		return "", false, nil
	}

	hexVal, alg, err := parseWantHash(want)
	if err != nil {
		return "", false, err
	}

	f, err := os.Open(path)
	if err != nil {
		return "", false, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	h := newHash(alg)
	if _, err := io.Copy(h, f); err != nil {
		return "", false, fmt.Errorf("hash %s: %w", path, err)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != hexVal {
		return alg, false, fmt.Errorf("%s: %s mismatch: want %s, got %s", path, alg, hexVal, got)
	}
	return alg, true, nil
}

func parseWantHash(want string) (hexVal, alg string, err error) {
	if i := strings.Index(want, ":"); i > 0 {
		alg, hexVal = want[:i], want[i+1:]
	} else {
		alg = guessHashAlg(len(want))
		if alg == "" {
			return "", "", fmt.Errorf("unrecognized hash format %q", want)
		}
		hexVal = want
	}
	if _, err := hex.DecodeString(hexVal); err != nil {
		return "", "", fmt.Errorf("invalid hex in hash %q: %w", want, err)
	}
	return hexVal, alg, nil
}

func guessHashAlg(n int) string {
	switch n {
	case 32:
		return "md5"
	case 40:
		return "sha1"
	case 64:
		return "sha256"
	case 128:
		return "sha512"
	default:
		return ""
	}
}

func newHash(alg string) hash.Hash {
	switch alg {
	case "md5":
		return md5.New()
	case "sha1":
		return sha1.New()
	case "sha256":
		return sha256.New()
	case "sha512":
		return sha512.New()
	default:
		panic("unsupported hash algorithm: " + alg)
	}
}
