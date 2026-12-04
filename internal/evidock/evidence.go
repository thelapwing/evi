package evidock

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Evidence struct {
	ID          string `yaml:"id"`
	Product     string `yaml:"product"`
	Requirement string `yaml:"requirement"`
	Path        string `yaml:"path"`
}

type LockedFile struct {
	Path   string `yaml:"path"`
	SHA256 string `yaml:"sha256"`
}

type EvidenceLock struct {
	SchemaVersion  int          `yaml:"schema_version"`
	LockedAt       string       `yaml:"locked_at"`
	EvidenceSHA256 string       `yaml:"evidence_sha256"`
	Declarations   []Evidence   `yaml:"declarations,omitempty"`
	Files          []LockedFile `yaml:"files"`
}

func decodeYAML(path string, target interface{}) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return fmt.Errorf("%s: expected exactly one YAML document", path)
		}
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func digest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (s *WorkspaceService) Validate(root string) (int, error) {
	entries, _, err := collectEvidence(root)
	return len(entries), err
}

func collectEvidence(root string) ([]Evidence, EvidenceLock, error) {
	lock := EvidenceLock{
		SchemaVersion: 2,
		Files:         []LockedFile{},
	}
	var declaration struct {
		Evidence *[]Evidence `yaml:"evidence"`
	}
	if err := decodeYAML(filepath.Join(root, "evidence.yaml"), &declaration); err != nil {
		return nil, lock, err
	}
	if declaration.Evidence == nil {
		return nil, lock, fmt.Errorf("evidence.yaml: evidence must be a list (use evidence: [] for an empty registry)")
	}
	entries := append([]Evidence{}, *declaration.Evidence...)
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	ids := make(map[string]bool)
	files := make(map[string][]byte)
	lockPath := filepath.Join(root, "evidence.lock.yaml")
	lockInfo, err := os.Stat(lockPath)
	if err != nil && !os.IsNotExist(err) {
		return nil, lock, fmt.Errorf("stat lock: %w", err)
	}
	for _, entry := range entries {
		if strings.TrimSpace(entry.ID) == "" || strings.TrimSpace(entry.Product) == "" ||
			strings.TrimSpace(entry.Requirement) == "" || strings.TrimSpace(entry.Path) == "" {
			return nil, lock, fmt.Errorf("evidence %q: id, product, requirement and path must be non-empty", entry.ID)
		}
		if ids[entry.ID] {
			return nil, lock, fmt.Errorf("duplicate evidence id %q", entry.ID)
		}
		ids[entry.ID] = true
		if filepath.IsAbs(entry.Path) || filepath.VolumeName(entry.Path) != "" {
			return nil, lock, fmt.Errorf("evidence %s: path must be workspace-relative", entry.ID)
		}
		path := filepath.Join(root, entry.Path)
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, lock, fmt.Errorf("evidence %s: resolve path: %w", entry.ID, err)
		}
		absoluteLock, err := filepath.Abs(lockPath)
		if err != nil {
			return nil, lock, fmt.Errorf("resolve lock path: %w", err)
		}
		if absolute == absoluteLock {
			return nil, lock, fmt.Errorf("evidence %s: cannot reference the generated lock file", entry.ID)
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, lock, fmt.Errorf("evidence %s: stat %s: %w", entry.ID, entry.Path, err)
		}
		if !info.Mode().IsRegular() {
			return nil, lock, fmt.Errorf("evidence %s: %s is not a regular file", entry.ID, entry.Path)
		}
		if lockInfo != nil && os.SameFile(info, lockInfo) {
			return nil, lock, fmt.Errorf("evidence %s: cannot reference the generated lock file", entry.ID)
		}
		content, ok := files[entry.Path]
		if !ok {
			content, err = os.ReadFile(path)
			if err != nil {
				return nil, lock, fmt.Errorf("evidence %s: read %s: %w", entry.ID, entry.Path, err)
			}
			files[entry.Path] = content
		}
	}
	canonical, err := json.Marshal(entries)
	if err != nil {
		return nil, lock, fmt.Errorf("encode evidence declarations: %w", err)
	}
	lock.EvidenceSHA256 = digest(canonical)
	lock.Declarations = entries
	for path, content := range files {
		lock.Files = append(lock.Files, LockedFile{Path: path, SHA256: digest(content)})
	}
	sort.Slice(lock.Files, func(i, j int) bool { return lock.Files[i].Path < lock.Files[j].Path })
	return entries, lock, nil
}

func (s *WorkspaceService) Lock(root string) (*EvidenceLock, error) {
	entries, lock, err := collectEvidence(root)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("cannot lock empty evidence")
	}
	lock.LockedAt = time.Now().UTC().Format(time.RFC3339Nano)
	content, err := yaml.Marshal(lock)
	if err != nil {
		return nil, fmt.Errorf("encode lock: %w", err)
	}
	if err := writeLock(root, content); err != nil {
		return nil, err
	}
	return &lock, nil
}

func writeLock(root string, content []byte) error {
	file, err := os.CreateTemp(root, ".evidence-lock-*")
	if err != nil {
		return fmt.Errorf("create temporary lock: %w", err)
	}
	name := file.Name()
	defer os.Remove(name)
	defer file.Close()
	if err := file.Chmod(0644); err != nil {
		return fmt.Errorf("set lock permissions: %w", err)
	}
	if _, err := file.Write(content); err != nil {
		return fmt.Errorf("write lock: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync lock: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close lock: %w", err)
	}
	if err := os.Rename(name, filepath.Join(root, "evidence.lock.yaml")); err != nil {
		return fmt.Errorf("replace lock: %w", err)
	}
	return nil
}

func (s *WorkspaceService) Verify(root string) (*EvidenceLock, error) {
	var stored EvidenceLock
	if err := decodeYAML(filepath.Join(root, "evidence.lock.yaml"), &stored); err != nil {
		return nil, err
	}
	if stored.SchemaVersion != 1 && stored.SchemaVersion != 2 {
		return nil, fmt.Errorf("unsupported lock schema_version %d", stored.SchemaVersion)
	}
	if _, err := time.Parse(time.RFC3339Nano, stored.LockedAt); err != nil {
		return nil, fmt.Errorf("invalid locked_at; generate a lock first: %w", err)
	}
	if stored.SchemaVersion >= 2 {
		canonical, err := json.Marshal(stored.Declarations)
		if err != nil {
			return nil, fmt.Errorf("encode locked declarations: %w", err)
		}
		if digest(canonical) != stored.EvidenceSHA256 {
			return nil, fmt.Errorf("lock declarations do not match evidence_sha256; inspect evidence.lock.yaml")
		}
	}
	entries, current, err := collectEvidence(root)
	if err != nil {
		return nil, err
	}
	var changes strings.Builder
	if stored.EvidenceSHA256 != current.EvidenceSHA256 {
		if stored.SchemaVersion == 1 {
			return nil, fmt.Errorf("evidence declarations changed since lock; schema 1 has no declaration details. Review evidence.yaml changes, then explicitly run evi lock to upgrade to schema 2")
		}
		changes.WriteString("\nevidence declarations changed since lock:")
		changes.WriteString(declarationChanges(stored.Declarations, entries))
	}
	if !reflect.DeepEqual(stored.Files, current.Files) {
		changes.WriteString("\nsource files or SHA-256 hashes differ from lock")
		changes.WriteString(evidenceChanges(entries, stored, current))
	}
	if changes.Len() > 0 {
		return nil, fmt.Errorf("evidence verification failed:%s", changes.String())
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("cannot verify empty evidence")
	}
	return &stored, nil
}

func declarationChanges(stored, current []Evidence) string {
	old := make(map[string]Evidence, len(stored))
	for _, entry := range stored {
		old[entry.ID] = entry
	}
	var details strings.Builder
	for _, entry := range current {
		previous, exists := old[entry.ID]
		if !exists {
			fmt.Fprintf(&details, "\n- %s [evidence: %s]: declaration added", entry.Path, entry.ID)
		} else if !reflect.DeepEqual(previous, entry) {
			fmt.Fprintf(&details, "\n- %s [evidence: %s]: declaration changed (previous path: %s; check labels and path)", entry.Path, entry.ID, previous.Path)
		}
		delete(old, entry.ID)
	}
	for _, entry := range stored {
		if _, exists := old[entry.ID]; exists {
			fmt.Fprintf(&details, "\n- %s [evidence: %s]: declaration removed", entry.Path, entry.ID)
		}
	}
	return details.String()
}

func evidenceChanges(entries []Evidence, stored, current EvidenceLock) string {
	files := make(map[string]string, len(stored.Files))
	for _, file := range stored.Files {
		files[file.Path] = file.SHA256
	}
	changedFiles := make(map[string]bool)
	for _, file := range current.Files {
		changedFiles[file.Path] = files[file.Path] != file.SHA256
	}

	var details strings.Builder
	for _, entry := range entries {
		if changedFiles[entry.Path] {
			fmt.Fprintf(&details, "\n- %s [evidence: %s]: file SHA-256 changed", entry.Path, entry.ID)
		}
	}
	if details.Len() == 0 {
		details.WriteString("\n- lock file records differ; inspect evidence.lock.yaml")
	}
	return details.String()
}
