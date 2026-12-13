package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Keep one flat destination per working root. Never follow a redirected OUT
// directory or an individual symlink, including a pre-existing target.
const outFolder = "OUT"

func outDirectory(root string) (string, error) {
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("작업 폴더의 절대 경로를 확인하세요")
	}
	dir := filepath.Join(root, outFolder)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	if err := outPlainDir(dir); err != nil {
		return "", err
	}
	return dir, nil
}

func outPlainDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("일반 폴더가 아닙니다: %s", dir)
	}
	return nil
}

func outName(folder, filename string, version int) string {
	stem := filepath.Base(folder) + "__" + strings.TrimSuffix(filename, filepath.Ext(filename))
	// Leave space for the version and extension even on 255-byte filesystems.
	if len(stem) > 212 {
		h := sha256.Sum256([]byte(stem))
		stem = strings.ToValidUTF8(stem[:192], "") + fmt.Sprintf("-%x", h[:8])
	}
	if version > 1 {
		stem += fmt.Sprintf("__%d", version)
	}
	return stem + ".out"
}

func openOutput(path string, info os.FileInfo) (*os.File, error) {
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("일반 파일만 복사할 수 있습니다: %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	now, err := f.Stat()
	if err != nil || !os.SameFile(info, now) || !now.Mode().IsRegular() {
		f.Close()
		return nil, fmt.Errorf("파일 확인 중 변경됨: %s", path)
	}
	return f, nil
}

// Equal length and timestamp do not imply identical output (for example,
// different SCF energies). Compare contents using bounded memory.
func outEqual(src *os.File, dst string, fi os.FileInfo) (bool, error) {
	other, err := openOutput(dst, fi)
	if err != nil {
		return false, err
	}
	defer other.Close()
	if _, err = src.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	left, right := make([]byte, 128<<10), make([]byte, 128<<10)
	for {
		n, err := src.Read(left)
		if n > 0 {
			if _, e := io.ReadFull(other, right[:n]); e != nil {
				return false, e
			}
			if !bytes.Equal(left[:n], right[:n]) {
				return false, nil
			}
		}
		if err == io.EOF {
			_, end := other.Read(right[:1])
			return end == io.EOF, nil
		}
		if err != nil {
			return false, err
		}
	}
}

// copyOutput returns the new basename or an empty string for an identical
// snapshot. Only the private staging file is ever removed. The source is
// opened read-only, never renamed, rewritten, or linked to the archive.
func copyOutput(root, path string) (string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".out") {
		return "", fmt.Errorf("OUT 파일만 모을 수 있습니다")
	}
	folder := filepath.Dir(path)
	dir := filepath.Join(root, outFolder)
	if (folder != root && filepath.Dir(folder) != root) || strings.EqualFold(folder, dir) {
		return "", fmt.Errorf("작업 폴더 안의 원본 OUT 파일을 선택하세요")
	}
	if err := outPlainDir(folder); err != nil {
		return "", err
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	src, err := openOutput(path, fi)
	if err != nil {
		return "", err
	}
	defer src.Close()
	dir, err = outDirectory(root)
	if err != nil {
		return "", err
	}
	var stage string
	var races int
	for version := 1; version <= 10000; version++ {
		name := outName(folder, fi.Name(), version)
		dst := filepath.Join(dir, name)
		prev, err := os.Lstat(dst)
		if err == nil {
			if prev.Mode().IsRegular() && !os.SameFile(prev, fi) && prev.Size() == fi.Size() {
				equal, err := outEqual(src, dst, prev)
				if err != nil {
					return "", err
				}
				if equal {
					return "", nil
				}
			}
			continue
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		if stage == "" {
			if _, err = src.Seek(0, io.SeekStart); err != nil {
				return "", err
			}
			tmp, err := os.CreateTemp(dir, ".nova-*.part")
			if err != nil {
				return "", err
			}
			stage = tmp.Name()
			defer os.Remove(stage)
			n, copyErr := io.Copy(tmp, src)
			if copyErr == nil {
				copyErr = tmp.Sync()
			}
			closeErr := tmp.Close()
			if copyErr != nil {
				return "", copyErr
			}
			if closeErr != nil {
				return "", closeErr
			}
			after, err := os.Lstat(path)
			if err != nil || !os.SameFile(fi, after) || after.Size() != fi.Size() ||
				n != fi.Size() || !after.ModTime().Equal(fi.ModTime()) {
				return "", fmt.Errorf("복사 중 원본이 변경되어 보류했습니다: %s", path)
			}
		}
		if err := outPlainDir(dir); err != nil {
			return "", err
		}
		if err := publishOutput(stage, dst); err != nil {
			if os.IsExist(err) && races < 16 {
				races++
				// A concurrent copy or an external file won the name. Check it.
				version--
				continue
			}
			return "", err
		}
		return name, nil
	}
	return "", fmt.Errorf("동일 이름의 OUT 파일이 너무 많습니다: %s", path)
}
