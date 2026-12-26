// Run "go run ./tools/package" from windows/ to build both portable archives.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"debug/pe"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func run(arch string, args ...string) {
	cmd := exec.Command("go", args...)
	if arch != "" {
		cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0")
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatal(err)
	}
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// Windows stores each version component in an unsigned 16-bit field.
func windowsVersion(version string) (string, error) {
	parts := strings.Split(version, ".")
	if len(parts) == 3 {
		for _, part := range parts {
			n, err := strconv.ParseUint(part, 10, 16)
			if err != nil || strconv.FormatUint(n, 10) != part {
				return "", fmt.Errorf("invalid Windows version component %q", part)
			}
		}
		return version + ".0", nil
	}
	return "", fmt.Errorf("expected MAJOR.MINOR.PATCH, got %q", version)
}

func main() {
	resourcesOnly := flag.Bool("resources-only", false, "generate Windows resources without building the archives")
	flag.Parse()
	raw, err := os.ReadFile("VERSION")
	check(err)
	version, err := windowsVersion(strings.TrimSpace(string(raw)))
	check(err)
	run("", "tool", "go-winres", "make", "--arch", "amd64,arm64", "--file-version", version, "--product-version", version)
	if *resourcesOnly {
		return
	}
	run("", "test", "./...")
	var sums strings.Builder
	for _, target := range []struct {
		arch, tag string
		machine   uint16
	}{
		{"amd64", "x64", pe.IMAGE_FILE_MACHINE_AMD64},
		{"arm64", "ARM64", pe.IMAGE_FILE_MACHINE_ARM64},
	} {
		name := "MochiClip-Windows-" + target.tag
		folder := filepath.Join("dist", name)
		check(os.MkdirAll(folder, 0755))
		exe := filepath.Join(folder, "MochiClip.exe")
		run(target.arch, "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -H=windowsgui", "-o", exe, ".")
		bin, err := pe.Open(exe)
		check(err)
		header, ok := bin.OptionalHeader.(*pe.OptionalHeader64)
		if !ok || header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI || bin.FileHeader.Machine != target.machine || bin.Section(".rsrc") == nil {
			log.Fatal("wrong Windows target, subsystem or missing resources in ", exe)
		}
		check(bin.Close())
		file, err := os.Create(folder + ".zip")
		check(err)
		hash := sha256.New()
		archive := zip.NewWriter(io.MultiWriter(file, hash))
		for _, source := range []string{exe, "README.md", "../LICENSE", "ThirdPartyNotices.txt"} {
			b, err := os.ReadFile(source)
			check(err)
			base := filepath.Base(source)
			if source != exe {
				check(os.WriteFile(filepath.Join(folder, base), b, 0644))
			}
			dest, err := archive.Create(base)
			check(err)
			_, err = dest.Write(b)
			check(err)
		}
		check(archive.Close())
		check(file.Close())
		fmt.Fprintf(&sums, "%x  %s.zip\n", hash.Sum(nil), name)
	}
	check(os.WriteFile(filepath.Join("dist", "SHA256SUMS.txt"), []byte(sums.String()), 0644))
	fmt.Print(sums.String())
}
