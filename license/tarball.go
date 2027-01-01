package license

import (
	"archive/tar"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

const (
	maxLicenseFileSize = 2 << 20
	maxLicenseFiles    = 128
	maxSampleFiles     = 400
	maxSampleBytes     = 8 << 10
	maxSampleFileSize  = 256 << 10
)

type archiveReader struct {
	io.Reader
	close func() error
}

func (a *archiveReader) Close() error {
	if a.close != nil {
		return a.close()
	}
	return nil
}

func openTarball(filename string) (*archiveReader, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	closeFile := func() error { return f.Close() }
	lower := strings.ToLower(filename)
	switch {
	case strings.HasSuffix(lower, ".tar"):
		return &archiveReader{Reader: f, close: closeFile}, nil
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		gz, err := gzip.NewReader(f)
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("open gzip %s: %w", filename, err)
		}
		return &archiveReader{Reader: gz, close: func() error {
			err1 := gz.Close()
			err2 := f.Close()
			return errors.Join(err1, err2)
		}}, nil
	case strings.HasSuffix(lower, ".tar.bz2"), strings.HasSuffix(lower, ".tbz2"):
		return &archiveReader{Reader: bzip2.NewReader(f), close: closeFile}, nil
	case strings.HasSuffix(lower, ".tar.xz"), strings.HasSuffix(lower, ".txz"):
		xr, err := xz.NewReader(f)
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("open xz %s: %w", filename, err)
		}
		return &archiveReader{Reader: xr, close: closeFile}, nil
	case strings.HasSuffix(lower, ".tar.zst"), strings.HasSuffix(lower, ".tzst"):
		zr, err := zstd.NewReader(f)
		if err != nil {
			f.Close()
			return nil, fmt.Errorf("open zstd %s: %w", filename, err)
		}
		return &archiveReader{Reader: zr, close: func() error {
			zr.Close()
			return f.Close()
		}}, nil
	default:
		f.Close()
		return nil, fmt.Errorf("unsupported source archive format: %s", filename)
	}
}

// stripTopComponent mirrors tar --strip-components=1 used by SourcePkg.
func stripTopComponent(name string) string {
	name = strings.TrimPrefix(name, "./")
	name = strings.TrimPrefix(name, "/")
	if i := strings.IndexByte(name, '/'); i >= 0 {
		return name[i+1:]
	}
	return name
}

func candidateKind(base string) (FileKind, bool) {
	lower := strings.ToLower(base)
	switch {
	case strings.HasPrefix(lower, "notice"):
		return FileNotice, true
	case strings.HasPrefix(lower, "copyright"):
		return FileCopyright, true
	case strings.HasPrefix(lower, "license"),
		strings.HasPrefix(lower, "licence"),
		strings.HasPrefix(lower, "copying"),
		strings.HasPrefix(lower, "unlicense"),
		strings.HasPrefix(lower, "patents"):
		return FileLicense, true
	default:
		return "", false
	}
}

// KindForPath classifies a license-related path; unknown paths default to
// FileLicense.
func KindForPath(p string) FileKind {
	base := p
	if _, after, ok := strings.CutLast(p, "/"); ok {
		base = after
	}
	if kind, ok := candidateKind(base); ok {
		return kind
	}
	return FileLicense
}

func isSourceSampleName(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, "readme") ||
		strings.HasPrefix(lower, "copying") ||
		strings.HasPrefix(lower, "license") ||
		strings.HasPrefix(lower, "licence") ||
		strings.HasPrefix(lower, "makefile") ||
		strings.HasPrefix(lower, "configure") {
		return true
	}
	for _, ext := range []string{
		".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", ".hh",
		".py", ".pl", ".pm", ".sh", ".bash", ".m4", ".ac", ".am",
		".go", ".rs", ".java", ".js", ".ts", ".rb", ".lua", ".mk",
		".txt", ".rst", ".md",
	} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

type scannedFile struct {
	rel  string
	kind FileKind
	data []byte
}

type tarballScan struct {
	primaryLicenses []scannedFile
	rootMaterials   []scannedFile
	reuseLicenses   []scannedFile
	auxLicenses     []scannedFile
	fallback        []scannedFile
	fallbackMat     []scannedFile
	samples         []string
}

// scanTarball streams a source tarball and collects license candidates and a
// bounded sample of source text used to resolve -only/-or-later ambiguity.
func scanTarball(filename string) (*tarballScan, error) {
	r, err := openTarball(filename)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	tr := tar.NewReader(r)
	scan := &tarballScan{}
	licenseCount := 0
	sampleCount := 0

	addFile := func(dst *[]scannedFile, rel string, kind FileKind, size int64, tr *tar.Reader) error {
		if size < 0 || size > maxLicenseFileSize || licenseCount >= maxLicenseFiles {
			return nil
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxLicenseFileSize+1))
		if err != nil {
			return err
		}
		if len(data) > maxLicenseFileSize {
			return nil
		}
		licenseCount++
		*dst = append(*dst, scannedFile{rel: rel, kind: kind, data: data})
		return nil
	}

	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read tar %s: %w", filename, err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		rel, err := SafeRelativePath(stripTopComponent(hdr.Name))
		if err != nil {
			continue
		}
		parts := strings.Split(rel, "/")
		base := parts[len(parts)-1]
		lowerBase := strings.ToLower(base)

		if parts[0] == "LICENSES" {
			if len(parts) == 2 && strings.HasSuffix(lowerBase, ".txt") {
				if err := addFile(&scan.reuseLicenses, rel, FileLicense, hdr.Size, tr); err != nil {
					return nil, err
				}
			} else {
				if err := addFile(&scan.auxLicenses, rel, FileLicense, hdr.Size, tr); err != nil {
					return nil, err
				}
			}
			continue
		}

		kind, isCandidate := candidateKind(base)
		if isCandidate {
			switch {
			case len(parts) == 1:
				if kind == FileLicense {
					if err := addFile(&scan.primaryLicenses, rel, kind, hdr.Size, tr); err != nil {
						return nil, err
					}
				} else {
					if err := addFile(&scan.rootMaterials, rel, kind, hdr.Size, tr); err != nil {
						return nil, err
					}
				}
				continue
			case len(parts) == 2 && kind == FileLicense:
				if err := addFile(&scan.fallback, rel, kind, hdr.Size, tr); err != nil {
					return nil, err
				}
				continue
			case len(parts) == 2 && kind != FileLicense:
				if err := addFile(&scan.fallbackMat, rel, kind, hdr.Size, tr); err != nil {
					return nil, err
				}
				continue
			}
			// Other license-named files outside the default bounded scope are
			// ignored and must not leak into the source header sample.
			continue
		}

		if sampleCount < maxSampleFiles && hdr.Size > 0 && hdr.Size <= maxSampleFileSize &&
			isSourceSampleName(base) {
			data, err := io.ReadAll(io.LimitReader(tr, maxSampleBytes))
			if err != nil {
				return nil, err
			}
			scan.samples = append(scan.samples, string(data))
			sampleCount++
		}
	}
	return scan, nil
}
