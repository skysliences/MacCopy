// Command notices regenerates ThirdPartyNotices.txt. Run "go run ./tools/notices.go"
// from windows/ with the same Go toolchain used to build the application.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type module struct {
	Path, Version, Dir string
	Main               bool
}

// Walk the app's actual build graph, not every module in go.mod. This skips
// tests, the resource compiler, native_webview2loader and unused platform code.
func dependencies() map[string]module {
	mods := make(map[string]module)
	for _, arch := range []string{"amd64", "arm64"} {
		cmd := exec.Command("go", "list", "-mod=readonly", "-deps", "-json=Module,ImportPath", ".")
		cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH="+arch, "CGO_ENABLED=0")
		cmd.Stderr = os.Stderr
		data, err := cmd.Output()
		if err != nil {
			log.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		for dec.More() {
			var pkg struct {
				ImportPath string
				Module     *module
			}
			if err := dec.Decode(&pkg); err != nil {
				log.Fatal(err)
			}
			if m := pkg.Module; m != nil && !m.Main {
				mods[m.Path] = *m
			} else if strings.HasPrefix(pkg.ImportPath, "vendor/golang.org/x/") {
				name := strings.Join(strings.Split(pkg.ImportPath, "/")[:4], "/")
				mods[name] = module{name, "(" + runtime.Version() + ")", filepath.Join(runtime.GOROOT(), "src", name), false}
			}
		}
	}
	return mods
}

func read(dir, name string) string {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		log.Fatal(err)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
}

// A few subcomponents carry independent terms in source comments. Fail if an
// upgrade changes a required notice, so it can be reviewed before packaging.
func inline(dir, file, first, last string) string {
	src := read(dir, file)
	start := strings.Index(src, first)
	if start < 0 || !strings.Contains(src[start:], last) {
		log.Fatalf("review the license in %s", file)
	}
	body := src[start : start+strings.Index(src[start:], last)+len(last)]
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		line = strings.TrimPrefix(strings.TrimPrefix(line, "//"), " *")
		lines[i] = strings.TrimSpace(line)
	}
	return strings.Join(lines, "\n")
}

func main() {
	// Group identical texts under all applicable names.
	groups := map[string][]string{}
	add := func(name, text string) { groups[text] = append(groups[text], name) }

	root := runtime.GOROOT()
	licenseDir := root
	if _, err := os.Stat(filepath.Join(root, "LICENSE")); os.IsNotExist(err) {
		licenseDir = filepath.Dir(root) // Homebrew
	}
	goName := "Go runtime and standard library (" + runtime.Version() + ")"
	add(goName, read(licenseDir, "LICENSE"))
	add(goName+" / PATENTS", read(root, "PATENTS"))
	for _, name := range []string{"sqrt.go", "exp.go", "cbrt.go"} {
		add("Go math / "+name, inline(root, "src/math/"+name, "Copyright (C)", "is preserved."))
	}
	for _, name := range []string{"edwards25519/scalar.go", "nistec/p256_ordinv.go"} {
		add("Go fiat-crypto / "+name, inline(root, "src/crypto/internal/fips140/"+name, "Copyright (c) 2015", "SUCH DAMAGE."))
	}

	for _, m := range dependencies() {
		name := m.Path + " " + m.Version
		add(name, read(m.Dir, "LICENSE"))
		for _, extra := range []string{"NOTICE", "PATENTS", "LICENSE-GO", "COPYRIGHT-MUSL", "SQLITE-LICENSE"} {
			if _, err := os.Stat(filepath.Join(m.Dir, extra)); !os.IsNotExist(err) {
				add(name+" / "+extra, read(m.Dir, extra))
			}
		}
		switch m.Path {
		case "github.com/wailsapp/go-webview2":
			add(name+" / webviewloader", read(m.Dir, "webviewloader/LICENSE"))
			add(name+" / go-ole", inline(m.Dir, "pkg/edge/guid.go", "The MIT License", "SOFTWARE."))
		case "modernc.org/libc":
			add(name+" / uint128", inline(m.Dir, "int128.go", "The MIT License", "SOFTWARE."))
			add(name+" / strtol", inline(m.Dir, "libc_windows.go", "Copyright (c) 1990", "SUCH DAMAGE."))
			const pthread = "pthread/pthread_windows_amd64.go"
			add(name+" / Lockless", inline(m.Dir, pthread, "Posix Threads library", "SUCH DAMAGE."))
			for _, year := range []string{"2011", "2013"} {
				add(name+" / mingw-w64 ("+year+")", inline(m.Dir, pthread, "Copyright (c) "+year, "DEALINGS IN THE SOFTWARE."))
			}
		}
	}

	var texts []string
	for text, labels := range groups {
		slices.Sort(labels)
		texts = append(texts, text)
	}
	slices.SortFunc(texts, func(a, b string) int { return strings.Compare(groups[a][0], groups[b][0]) })
	var out strings.Builder
	out.WriteString("MochiClip for Windows (x64 and ARM64)\nThird-party notices\n")
	for _, text := range texts {
		fmt.Fprintf(&out, "\n%s\n%s\n\n%s\n", strings.Repeat("=", 74), strings.Join(groups[text], "\n"), text)
	}
	if err := os.WriteFile("ThirdPartyNotices.txt", []byte(out.String()), 0644); err != nil {
		log.Fatal(err)
	}
}
