package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

const version = "0.22.0"

// SHA-256 of the GitHub release archives, pinned independently of downloads.
var digests = map[string]string{
	"macos_arm64": "54e0789a2f0f6255b499c59c1471afb4ac3d36a89d26ee6d7875b712c051eaa0",
	"macos_amd64": "ca24d55fe0c3a9da4c3e2eaf7d1e6f72a41d0b967808de49a47012fcd62b3e1e",
	"linux_arm64": "99927c93807029a8cf7104405808f9dca0c428c0edbf6ab9f25254c9475b5ff2",
	"linux_amd64": "6b75557db63a7c6e43701bc8d6a74d4cc3a1dca48c82bb1f08f4b9809345c816",
}

func install(path string) error {
	system := runtime.GOOS
	if system == "darwin" {
		system = "macos"
	}
	target := system + "_" + runtime.GOARCH
	digest, ok := digests[target]
	if !ok {
		return fmt.Errorf("unsupported target %s", target)
	}
	url := "https://github.com/psviderski/uncloud/releases/download/v" + version + "/uc_" + target + ".tar.gz"
	fmt.Fprintf(os.Stderr, "pk: uc missing, installing %s at %s\n", version, path)
	client := http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	return unpack(path, resp.Body, digest)
}

func unpack(path string, body io.Reader, digest string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	archive, err := os.CreateTemp(dir, "archive-*")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(archive, hash), io.LimitReader(body, 128<<20)); err != nil {
		return err
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != digest {
		return errors.New("uc archive checksum mismatch")
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	defer gz.Close()
	reader := tar.NewReader(gz)
	header, err := reader.Next()
	if err != nil {
		return err
	}
	if header.Name != "uc" || header.Typeflag != tar.TypeReg || header.Size <= 0 || header.Size > 256<<20 {
		return errors.New("unexpected uc archive entry")
	}
	binary, err := os.CreateTemp(dir, "uc-*")
	if err != nil {
		return err
	}
	defer os.Remove(binary.Name())
	_, err = io.Copy(binary, reader)
	closeErr := binary.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Chmod(binary.Name(), 0700); err != nil {
		return err
	}
	// Publish only a complete binary. A concurrent installer may have won.
	if err := os.Link(binary.Name(), path); !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}
