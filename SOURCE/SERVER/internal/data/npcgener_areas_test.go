package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChannelNPCGenerAreaIndex(t *testing.T) {
	root := t.TempDir()
	write := func(relativePath, body string) {
		t.Helper()
		path := filepath.Join(root, relativePath)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("NPCGener.txt", "# [10]\nLeader: BaseNPC\nStartX: 2100\nStartY: 2100\n")
	write("areas/a/NPCGener.txt", "# [20]\nLeader: AreaA\nStartX: 2101\nStartY: 2100\n")
	write("areas/z/NPCGener.txt", "#* [30]\n# [31]\nLeader: AreaZ\nStartX: 2102\nStartY: 2100\n")
	write("areas/unused/NPCGener.txt", "# [40]\nLeader: Unused\nStartX: 40\nStartY: 40\n")
	write("events/RvR.txt", "# [50]\nLeader: EventActor\nStartX: 50\nStartY: 50\n")
	base := filepath.Join(root, "NPCGener.txt")
	standalone, err := LoadChannelNPCGener(base)
	if err != nil || len(standalone) != 1 {
		t.Fatalf("load without area index: groups=%v, err=%v", standalone, err)
	}
	write("areas/index.txt", "# preferred order\r\n\r\nz\r\na\r\n")
	groups, err := LoadChannelNPCGener(base)
	if err != nil {
		t.Fatal(err)
	}
	wantLabels := []int{10, 30, 31, 20}
	if len(groups) != len(wantLabels) {
		t.Fatalf("got %d groups, want %d", len(groups), len(wantLabels))
	}
	for i, want := range wantLabels {
		if groups[i].Index != i || groups[i].Label != want || groups[i].Enabled != (want != 30) {
			t.Fatalf("group %d = %+v, want index %d and label %d", i, groups[i], i, want)
		}
	}
	for _, tc := range []struct{ index, cause string }{
		{"a\na\n", "duplicate public generator area"},
		{"../events\n", "invalid public generator area"},
		{"missing\n", "load public generator area"},
	} {
		write("areas/index.txt", tc.index)
		if _, err := LoadChannelNPCGener(base); err == nil || !strings.Contains(err.Error(), tc.cause) {
			t.Fatalf("index %q: got %v, want %q", tc.index, err, tc.cause)
		}
	}
}
