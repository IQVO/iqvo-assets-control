// Package bundle holds a pushed System Assets bundle (POST /v1/system-bundles) and its
// invariants: a kebab-case application id, a SemVer version, the two mandatory descriptors and
// bounded relative file paths. A bundle version is immutable (standard E-2).
package bundle

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/IQVO/iqvo-assets-control/internal/domain/landscape"
)

// Limits of one pushed bundle.
const (
	MaxFiles     = 64
	MaxFileBytes = 4 << 20
	MaxTotal     = 16 << 20
)

// ErrInvalid wraps every validation failure.
var ErrInvalid = errors.New("invalid bundle")

var appIDRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// Pushed is one pushed bundle.
type Pushed struct {
	Application    string
	Version        string
	Files          map[string]string
	SHA256         string
	ReceivedAt     time.Time
	IdempotencyKey string
}

// New validates a pushed bundle and computes its digest.
func New(application, version string, files map[string]string, receivedAt time.Time, key string) (Pushed, error) {
	if !appIDRE.MatchString(application) {
		return Pushed{}, fmt.Errorf("%w: application must be a kebab-case repository name", ErrInvalid)
	}
	if !landscape.IsVersion(version) || strings.HasPrefix(version, "v") {
		return Pushed{}, fmt.Errorf("%w: version must be MAJOR.MINOR.PATCH", ErrInvalid)
	}
	if len(files) == 0 || len(files) > MaxFiles {
		return Pushed{}, fmt.Errorf("%w: files must hold 1 to %d entries", ErrInvalid, MaxFiles)
	}
	total := 0
	for name, content := range files {
		if err := validFile(name, content); err != nil {
			return Pushed{}, err
		}
		total += len(content)
	}
	if total > MaxTotal {
		return Pushed{}, fmt.Errorf("%w: the files exceed %d bytes", ErrInvalid, MaxTotal)
	}
	for _, required := range []string{landscape.BundleApplicationFile, landscape.BundleAssetsFile} {
		if _, ok := files[required]; !ok {
			return Pushed{}, fmt.Errorf("%w: %s is required", ErrInvalid, required)
		}
	}
	return Pushed{Application: application, Version: version, Files: files, SHA256: Digest(files),
		ReceivedAt: receivedAt.UTC(), IdempotencyKey: key}, nil
}

func validFile(name, content string) error {
	clean := path.Clean(name)
	if name == "" || clean != name || path.IsAbs(name) || strings.HasPrefix(clean, "..") {
		return fmt.Errorf("%w: %q is not a clean relative path", ErrInvalid, name)
	}
	if len(content) > MaxFileBytes {
		return fmt.Errorf("%w: %s exceeds %d bytes", ErrInvalid, name, MaxFileBytes)
	}
	if !utf8.ValidString(content) {
		return fmt.Errorf("%w: %s is not UTF-8", ErrInvalid, name)
	}
	return nil
}

// Digest is the sha256 of the files in SHA256SUMS form (sorted `<sha256>  <path>` lines).
func Digest(files map[string]string) string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var sums strings.Builder
	for _, n := range names {
		s := sha256.Sum256([]byte(files[n]))
		sums.WriteString(hex.EncodeToString(s[:]) + "  " + n + "\n")
	}
	total := sha256.Sum256([]byte(sums.String()))
	return hex.EncodeToString(total[:])
}

// Decode turns a pushed bundle into an import input with decode for each file; files that are
// neither YAML nor JSON (SHA256SUMS) are not decoded. Every file keeps its bytes in Raw.
func (p Pushed) Decode(decode func(name string, content []byte) (landscape.Doc, error)) (landscape.Bundle, error) {
	b := landscape.Bundle{Application: p.Application, Version: p.Version, Repository: "pushed:" + p.Application,
		Path: "system/" + p.Version, Pushed: true, Commit: p.SHA256, Files: map[string]landscape.Doc{},
		Raw: map[string][]byte{}}
	for name, content := range p.Files {
		b.Raw[name] = []byte(content)
		switch strings.ToLower(path.Ext(name)) {
		case ".yaml", ".yml", ".json":
		default:
			continue
		}
		doc, err := decode(name, []byte(content))
		if err != nil {
			return landscape.Bundle{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		b.Files[name] = doc
	}
	return b, nil
}
