package webadmin

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestOpenAPIDescribesEveryRoute compares the API document with the routes of
// the panel, the website and the payment process. The website types come from it.
func TestOpenAPIDescribesEveryRoute(t *testing.T) {
	routes := map[string]bool{}
	route := regexp.MustCompile(`"(GET|POST|PUT|PATCH|DELETE) (/api/[^"]+)"`)
	for _, dir := range []string{".", "../playerportal", "../payments"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: files=%d err=%v", dir, len(files), err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, match := range route.FindAllStringSubmatch(string(raw), -1) {
				routes[match[1]+" "+match[2]] = true
			}
		}
	}
	raw, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	documented, path := map[string]bool{}, ""
	paths, _, _ := strings.Cut(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\ncomponents:")
	line := regexp.MustCompile(`(?m)^  (/\S+):$|^    (get|post|put|patch|delete):$`)
	for _, match := range line.FindAllStringSubmatch(paths, -1) {
		if match[1] != "" {
			path = match[1]
		} else if strings.HasPrefix(path, "/api/") {
			documented[strings.ToUpper(match[2])+" "+path] = true
		}
	}
	if len(routes) < 80 {
		t.Fatalf("read %d routes from the source", len(routes))
	}
	for name := range routes {
		if !documented[name] {
			t.Errorf("openapi.yaml does not describe %s", name)
		}
	}
	for name := range documented {
		if !routes[name] {
			t.Errorf("openapi.yaml describes %s, but no route has it", name)
		}
	}
}
