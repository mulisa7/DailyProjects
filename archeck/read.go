package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
)

// ReadArchive detects the format from magic bytes and lists the entries
// without extracting anything.
func ReadArchive(p string) ([]Entry, int64, string, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, 0, "", err
	}
	if st.IsDir() {
		return nil, 0, "", errors.New("is a directory, not an archive")
	}
	if st.Size() == 0 {
		return nil, 0, "", errors.New("file is empty")
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, 0, "", err
	}
	defer f.Close()
	head := make([]byte, 6)
	n, _ := io.ReadFull(f, head)
	head = head[:n]

	switch {
	case n >= 4 && head[0] == 'P' && head[1] == 'K':
		es, err := readZip(p)
		return es, st.Size(), "zip", err
	case n >= 2 && head[0] == 0x1f && head[1] == 0x8b:
		if _, err := f.Seek(0, 0); err != nil {
			return nil, 0, "", err
		}
		gz, err := gzip.NewReader(bufio.NewReader(f))
		if err != nil {
			return nil, 0, "", fmt.Errorf("bad gzip header: %w", err)
		}
		es, err := readTar(gz)
		return es, st.Size(), "tar.gz", err
	default:
		if _, err := f.Seek(0, 0); err != nil {
			return nil, 0, "", err
		}
		es, err := readTar(f)
		if err != nil {
			return nil, 0, "", errors.New("not a recognised zip, tar or tar.gz file")
		}
		return es, st.Size(), "tar", nil
	}
}

func readZip(p string) ([]Entry, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return nil, fmt.Errorf("cannot read zip: %w", err)
	}
	defer zr.Close()
	var out []Entry
	for _, f := range zr.File {
		m := f.Mode()
		e := Entry{Name: f.Name, Kind: "file", Size: int64(f.UncompressedSize64)}
		switch {
		case m&os.ModeSymlink != 0:
			e.Kind = "symlink"
			rc, err := f.Open()
			if err == nil {
				b, _ := io.ReadAll(io.LimitReader(rc, 4096))
				rc.Close()
				e.Target = string(b)
			}
		case m.IsDir() || (len(f.Name) > 0 && (f.Name[len(f.Name)-1] == '/')):
			e.Kind = "dir"
		case m&(os.ModeDevice|os.ModeNamedPipe|os.ModeSocket) != 0:
			e.Kind = "device"
		}
		e.Mode = unixMode(m)
		out = append(out, e)
	}
	return out, nil
}

func unixMode(m os.FileMode) uint32 {
	v := uint32(m.Perm())
	if m&os.ModeSetuid != 0 {
		v |= 04000
	}
	if m&os.ModeSetgid != 0 {
		v |= 02000
	}
	return v
}

func readTar(r io.Reader) ([]Entry, error) {
	tr := tar.NewReader(r)
	var out []Entry
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			if len(out) == 0 {
				return nil, fmt.Errorf("cannot read tar: %w", err)
			}
			return out, fmt.Errorf("tar is damaged after %d entries: %w", len(out), err)
		}
		e := Entry{Name: h.Name, Size: h.Size, Mode: uint32(h.Mode) & 07777, Kind: "other"}
		switch h.Typeflag {
		case tar.TypeReg, tar.TypeRegA:
			e.Kind = "file"
		case tar.TypeDir:
			e.Kind = "dir"
			e.Size = 0
		case tar.TypeSymlink:
			e.Kind, e.Target, e.Size = "symlink", h.Linkname, 0
		case tar.TypeLink:
			e.Kind, e.Target, e.Size = "hardlink", h.Linkname, 0
		case tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			e.Kind, e.Size = "device", 0
		case tar.TypeXGlobalHeader:
			continue
		}
		out = append(out, e)
	}
}
