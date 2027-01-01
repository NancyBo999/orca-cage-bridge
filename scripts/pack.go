// Command pack builds a macOS ZIP with explicit UTF-8 flags for localized
// launchers. Only a prepared directory of regular release files is accepted.
package main

import (
	"archive/zip"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	if len(os.Args) != 2 || filepath.Base(os.Args[1]) != os.Args[1] || !strings.HasPrefix(os.Args[1], "Orca-Cage-Bridge-") {
		fmt.Fprintln(os.Stderr, "usage: pack Orca-Cage-Bridge-<version>-macOS")
		os.Exit(2)
	}
	if err := pack(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func pack(root string) error {
	f, err := os.OpenFile(root+".zip", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	w := zip.NewWriter(f)
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Orca includes the two checked-in plugin metadata files in its
		// approval fingerprint. Keep the source and zip plugin identical.
		metadata := filepath.Dir(path) == filepath.Join(root, "button") &&
			!d.IsDir() && (d.Name() == ".gitignore" || d.Name() == ".gitattributes")
		if strings.HasPrefix(d.Name(), ".") && !metadata {
			return fmt.Errorf("hidden release file %q", path)
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unexpected release file %q", path)
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(path)
		header.Method = zip.Deflate
		entry, err := w.CreateHeader(header)
		if err != nil {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = entry.Write(body)
		return err
	})
	endErr := w.Close()
	closeErr := f.Close()
	if walkErr != nil {
		return walkErr
	}
	if endErr != nil {
		return endErr
	}
	return closeErr
}
