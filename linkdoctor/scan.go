package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// Kinds of findings.
const (
	KindOK       = "ok"
	KindBroken   = "broken"
	KindLoop     = "loop"
	KindAbsolute = "absolute"
	KindEscapes  = "escapes"
)

// Finding describes one symlink.
type Finding struct {
	Path      string `json:"path"`   // relative to the scanned root, slash separated
	Target    string `json:"target"` // raw readlink value
	Kind      string `json:"kind"`
	Suggested string `json:"suggested,omitempty"` // relative target, only for KindAbsolute
}

// Options controls a scan.
type Options struct {
	ExcludeDirs []string // directory base names to skip
}

// Scan walks root and classifies every symlink found. Symlinks to directories
// are not followed.
func Scan(root string, opt Options) ([]Finding, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, err
	}
	skip := map[string]bool{}
	for _, d := range opt.ExcludeDirs {
		skip[d] = true
	}

	var out []Finding
	var walkErrs []string
	err = filepath.WalkDir(realRoot, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			walkErrs = append(walkErrs, werr.Error())
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != realRoot && skip[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		rel, _ := filepath.Rel(realRoot, p)
		f, ferr := classify(p, filepath.ToSlash(rel), absRoot, realRoot)
		if ferr != nil {
			walkErrs = append(walkErrs, ferr.Error())
			return nil
		}
		out = append(out, f)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	if len(walkErrs) > 0 {
		return out, &PartialError{Msgs: walkErrs}
	}
	return out, nil
}

// PartialError means the scan finished but some entries could not be read.
type PartialError struct{ Msgs []string }

func (e *PartialError) Error() string {
	return fmt.Sprintf("%d entries could not be read (first: %s)", len(e.Msgs), e.Msgs[0])
}

func classify(p, rel, absRoot, realRoot string) (Finding, error) {
	target, err := os.Readlink(p)
	if err != nil {
		return Finding{}, err
	}
	f := Finding{Path: rel, Target: target}

	_, serr := os.Stat(p)
	switch {
	case serr == nil:
	case errors.Is(serr, syscall.ELOOP):
		f.Kind = KindLoop
		return f, nil
	case errors.Is(serr, fs.ErrNotExist) || errors.Is(serr, syscall.ENOTDIR):
		f.Kind = KindBroken
		return f, nil
	default:
		return Finding{}, fmt.Errorf("%s: %w", rel, serr)
	}

	if filepath.IsAbs(target) {
		if inRoot, ok := relToRoot(target, absRoot, realRoot); ok {
			f.Kind = KindAbsolute
			dir := filepath.Dir(filepath.FromSlash(rel))
			if r, err := filepath.Rel(dir, inRoot); err == nil {
				f.Suggested = filepath.ToSlash(r)
			}
			return f, nil
		}
	}

	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return Finding{}, fmt.Errorf("%s: %w", rel, err)
	}
	if !within(realRoot, real) {
		f.Kind = KindEscapes
		return f, nil
	}
	f.Kind = KindOK
	return f, nil
}

// relToRoot returns target expressed relative to the root, if it lies inside.
func relToRoot(target string, bases ...string) (string, bool) {
	t := filepath.Clean(target)
	for _, b := range bases {
		if within(b, t) {
			r, _ := filepath.Rel(b, t)
			return r, true
		}
	}
	return "", false
}

func within(base, p string) bool {
	r, err := filepath.Rel(base, p)
	if err != nil {
		return false
	}
	return r == "." || (r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)))
}

// Fix rewrites absolute-inside links as relative ones. With dryRun it only
// reports. It returns the findings that were (or would be) changed.
func Fix(root string, findings []Finding, dryRun bool) ([]Finding, error) {
	var changed []Finding
	for _, f := range findings {
		if f.Kind != KindAbsolute || f.Suggested == "" {
			continue
		}
		if !dryRun {
			full := filepath.Join(root, filepath.FromSlash(f.Path))
			if err := replaceLink(full, f.Suggested); err != nil {
				return changed, fmt.Errorf("%s: %w", f.Path, err)
			}
		}
		changed = append(changed, f)
	}
	return changed, nil
}

// replaceLink swaps a symlink atomically by creating a temp link and renaming it.
func replaceLink(path, newTarget string) error {
	tmp := path + ".linkdoctor.tmp"
	_ = os.Remove(tmp)
	if err := os.Symlink(filepath.FromSlash(newTarget), tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
