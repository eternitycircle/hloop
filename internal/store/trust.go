package store

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Trust: a project's .loop/ folder decides which programs hloop starts and
// with what arguments (config.json, adapters/, prompts/). That folder can
// arrive from a git clone, or be edited by an agent. hloop therefore records a
// fingerprint of those files when a human sets the project up or changes it
// through a command, and refuses to start any harness if the files differ from
// what a human last approved. `hloop trust` re-approves after a review.

// GuardrailsFile holds the project's approval tiers and stop conditions.
const GuardrailsFile = "GUARDRAILS.md"

func trustPath() string { return filepath.Join(ConfigHome(), "trust.json") }

// TrustPath returns the path to the host trust store file (used by doctor sandbox self-tests).
func TrustPath() string { return trustPath() }

func trustKey(root string) string {
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	if a, err := filepath.Abs(root); err == nil {
		root = a
	}
	return filepath.Clean(root)
}

type fingerprintedFile struct {
	rel    string
	data   []byte
	digest [32]byte
}

// readFingerprintedFiles reads each fingerprinted file in .loop/ exactly once,
// returning them in sorted slash-path order.
func (p Project) readFingerprintedFiles() ([]fingerprintedFile, error) {
	var files []string
	add := func(rel string) { files = append(files, rel) }
	add(ConfigFile)
	// GUARDRAILS.md tells every agent what it may not do; an agent loosening it
	// must not take effect without a human seeing it.
	if _, err := os.Stat(p.Path(GuardrailsFile)); err == nil {
		add(GuardrailsFile)
	}
	loopDir, _ := filepath.Abs(p.Dir())
	if r, err := filepath.EvalSymlinks(loopDir); err == nil {
		loopDir = r
	}
	for _, sub := range []string{"adapters", "prompts"} {
		var walkErr error
		_ = filepath.WalkDir(p.Path(sub), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 {
				resolved, rerr := filepath.EvalSymlinks(path)
				if rerr != nil || (!strings.HasPrefix(resolved, loopDir+string(os.PathSeparator)) && resolved != loopDir) {
					walkErr = os.ErrPermission
					return walkErr
				}
			}
			if !d.IsDir() {
				if rel, e := filepath.Rel(p.Dir(), path); e == nil {
					add(filepath.ToSlash(rel))
				}
			}
			return nil
		})
		if walkErr != nil {
			return nil, walkErr
		}
	}
	sort.Strings(files)
	var out []fingerprintedFile
	for _, rel := range files {
		b, err := os.ReadFile(p.Path(filepath.FromSlash(rel)))
		if err != nil {
			if rel == ConfigFile {
				return nil, err
			}
			continue
		}
		out = append(out, fingerprintedFile{
			rel:    rel,
			data:   b,
			digest: sha256.Sum256(b),
		})
	}
	return out, nil
}

// FingerprintParts hashes each file in .loop/ that controls what gets
// executed or what the agents are told to do, keyed by its path in .loop/.
func (p Project) FingerprintParts() (map[string]string, error) {
	files, err := p.readFingerprintedFiles()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(files))
	for _, f := range files {
		out[f.rel] = hex.EncodeToString(f.digest[:])
	}
	return out, nil
}

func computeV2Fingerprint(files []fingerprintedFile) string {
	h := sha256.New()
	var lenBuf [8]byte
	for _, f := range files {
		binary.BigEndian.PutUint64(lenBuf[:], uint64(len(f.rel)))
		h.Write(lenBuf[:])
		h.Write([]byte(f.rel))
		h.Write(f.digest[:])
	}
	return "v2:" + hex.EncodeToString(h.Sum(nil))
}

func computeLegacyFingerprint(files []fingerprintedFile) string {
	h := sha256.New()
	for _, f := range files {
		h.Write([]byte(f.rel))
		h.Write([]byte{0})
		h.Write(f.data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Fingerprint combines the fingerprinted files into a canonical length-prefixed
// v2 digest ("v2:<hex>") derived from a single read of each file.
func (p Project) Fingerprint() (string, error) {
	files, err := p.readFingerprintedFiles()
	if err != nil {
		return "", err
	}
	return computeV2Fingerprint(files), nil
}

// legacyFingerprint computes the pre-v2 (0.3.0–0.7.0) fingerprint formula.
// It exists only for migrating existing trust.json entries and can be removed
// after v1.0.0.
func (p Project) legacyFingerprint() (string, error) {
	files, err := p.readFingerprintedFiles()
	if err != nil {
		return "", err
	}
	return computeLegacyFingerprint(files), nil
}

// ChangedParts lists the fingerprinted files that differ between two
// FingerprintParts results (added, removed or modified).
func ChangedParts(before, after map[string]string) []string {
	var out []string
	for k, v := range after {
		if before[k] != v {
			out = append(out, k)
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func loadTrust() map[string]string {
	m := map[string]string{}
	_ = readJSON(trustPath(), &m)
	return m
}

// IsTrusted reports whether the project's executable configuration is exactly
// what a human last approved. Legacy bare-hex entries are transparently
// upgraded to v2 on match.
func (p Project) IsTrusted() bool {
	key := trustKey(p.Root)
	stored := loadTrust()[key]
	if stored == "" {
		return false
	}
	files, err := p.readFingerprintedFiles()
	if err != nil {
		return false
	}
	v2 := computeV2Fingerprint(files)
	if strings.HasPrefix(stored, "v2:") {
		return stored == v2
	}
	if len(stored) == 64 {
		if stored == computeLegacyFingerprint(files) {
			_ = withFileLock(trustPath()+".lock", func() error {
				m := loadTrust()
				if m[key] == stored {
					m[key] = v2
					return writeJSON(trustPath(), m, 0o600)
				}
				return nil
			})
			return true
		}
	}
	return false
}

// HasTrustRecord reports whether the project was ever approved on this machine.
func (p Project) HasTrustRecord() bool {
	_, ok := loadTrust()[trustKey(p.Root)]
	return ok
}

// Trust records the current fingerprint as approved.
func (p Project) Trust() error {
	fp, err := p.Fingerprint()
	if err != nil {
		return err
	}
	return withFileLock(trustPath()+".lock", func() error {
		m := loadTrust()
		m[trustKey(p.Root)] = fp
		return writeJSON(trustPath(), m, 0o600)
	})
}

// Untrust removes the approval (used when a project is unregistered).
func (p Project) Untrust() error {
	return withFileLock(trustPath()+".lock", func() error {
		m := loadTrust()
		delete(m, trustKey(p.Root))
		return writeJSON(trustPath(), m, 0o600)
	})
}

// ErrUntrusted explains how to get out of the untrusted state.
type ErrUntrusted struct {
	Root    string
	Changed bool // true if it was approved before and has changed since
}

func (e ErrUntrusted) Error() string {
	why := "has not been approved on this machine"
	if e.Changed {
		why = "changed since you last approved it (an agent, a git pull or a manual edit modified config.json, GUARDRAILS.md, adapters/ or prompts/)"
	}
	return "the loop configuration in " + filepath.Join(e.Root, DirName) + " " + why + ".\n" +
		"hloop will not start any program from it until you review it:\n" +
		"  hloop trust --show     (what would run)\n" +
		"  hloop trust            (approve it)"
}

// RequireTrust returns ErrUntrusted unless the configuration is approved.
func (p Project) RequireTrust() error {
	if p.IsTrusted() {
		return nil
	}
	return ErrUntrusted{Root: p.Root, Changed: p.HasTrustRecord()}
}

// PreserveTrust is for commands that legitimately change the executable
// configuration. Call it before the change; call the returned function after.
// The new state is approved only if the old state was already approved, so a
// tampered project is never blessed by an unrelated command.
func (p Project) PreserveTrust() func() {
	was := p.IsTrusted()
	return func() {
		if was {
			_ = p.Trust()
		}
	}
}
