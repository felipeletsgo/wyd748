package networkpolicy

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/model"
)

func TestReadPrefixesRejectsMalformedJSONAndMergeSortsMixedFamiliesAndPrefixLengths(t *testing.T) {
	dir := t.TempDir()
	badJSON := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(badJSON, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPrefixes(badJSON); err == nil || !strings.Contains(err.Error(), "JSON invalido") {
		t.Fatalf("ReadPrefixes(broken.json) err = %v, want JSON invalido", err)
	}

	feedPath := filepath.Join(dir, "feed.txt")
	if err := os.WriteFile(feedPath, []byte("198.51.100.0/25\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := model.NetworkAdmissionFile{
		Version: model.NetworkAdmissionVersion,
		Rules: []model.NetworkAdmissionRule{
			{CIDR: netip.MustParsePrefix("2001:db8::/32"), Action: model.NetworkAdmissionDeny, Source: "manual"},
			{CIDR: netip.MustParsePrefix("198.51.100.0/24"), Action: model.NetworkAdmissionDeny, Source: "manual"},
		},
	}
	merged, err := Merge(base, Import{
		Source: "feed",
		Action: model.NetworkAdmissionAllow,
		Paths:  []string{feedPath},
	})
	if err != nil {
		t.Fatalf("Merge mixed families and prefix lengths: %v", err)
	}
	if len(merged.Rules) != 3 ||
		merged.Rules[0].CIDR != netip.MustParsePrefix("198.51.100.0/24") ||
		merged.Rules[1].CIDR != netip.MustParsePrefix("198.51.100.0/25") ||
		merged.Rules[2].CIDR != netip.MustParsePrefix("2001:db8::/32") {
		t.Fatalf("Merge sort order = %+v", merged.Rules)
	}

	outPath := filepath.Join(dir, "policy.json")
	if err := WriteAtomic(outPath, merged); err != nil {
		t.Fatalf("WriteAtomic valid policy: %v", err)
	}
}

func TestMergeRejectsCombinedRuleSetExceedingMaximumCapacity(t *testing.T) {
	dir := t.TempDir()
	feedPath := filepath.Join(dir, "extra.txt")
	if err := os.WriteFile(feedPath, []byte("198.51.100.0/24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rules := make([]model.NetworkAdmissionRule, model.MaxNetworkAdmissionRules)
	for i := range rules {
		addr := netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)})
		rules[i] = model.NetworkAdmissionRule{
			CIDR:   netip.PrefixFrom(addr, 32),
			Action: model.NetworkAdmissionDeny,
			Source: "base",
		}
	}
	base := model.NetworkAdmissionFile{
		Version: model.NetworkAdmissionVersion,
		Rules:   rules,
	}
	if _, err := Merge(base, Import{
		Source: "extra",
		Action: model.NetworkAdmissionDeny,
		Paths:  []string{feedPath},
	}); err == nil {
		t.Fatal("Merge accepted combined rule count above MaxNetworkAdmissionRules")
	}
}
