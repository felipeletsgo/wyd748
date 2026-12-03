package wire

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

func optimizationAttackTargets() []SkillTarget {
	targets := make([]SkillTarget, 14)
	for i := range targets {
		targets[i] = SkillTarget{ID: uint16(60 + i), Damage: 1000 + uint32(i)*20000, MaxHP: 800000}
	}
	targets[1].Miss = true
	targets[2].Heal = 10
	targets[3].Heal = 65536
	return targets
}

func TestOptimizationAttackPacketCorpus(t *testing.T) {
	hash := sha256.New()
	feed := func(packet []byte) {
		hash.Write([]byte{byte(len(packet))})
		hash.Write(packet)
	}
	targets := optimizationAttackTargets()
	feed(AttackHit(1, 2, 3, 4, 5, 6, 100000, 200000, 0xACDC0183, 100000))
	feed(SkillHit(1, 2, 3, 4, 5, 6, 111, 100000, 0xABCD0172, 99, 92, 7, 6))
	feed(SkillHitExtended(1, 2, 3, 4, 5, 6, 111, 100000, 0xABCD0172, 99, 92, 7, 6))
	for _, miss := range []bool{false, true} {
		feed(AttackHitWideResult(1, 2, 3, 4, 5, 6, 100000, 200000, 0xACDC0183, 100000, 11, miss))
	}
	for _, flank := range []uint32{0, 16, 100000} {
		feed(AttackHitWideFlankResult(1, 2, 3, 4, 5, 6, 100000, 200000, 0xACDC0183, 100000, 11, flank))
	}
	for _, count := range []int{0, 1, 2, 3, 13, len(targets)} {
		feed(AttackHitsWideTwoResult(1, 3, 4, 5, 6, 0xABCD0172, 65536, 9, targets[:count]))
		for _, max := range []int{0, 1, 2, 13} {
			feed(SkillHits(1, 3, 4, 5, 6, 0xABCD0172, 65536, 84, 19, 23, max, targets[:count]))
		}
	}
	const want = "178725deef28ad1a7f1787a2120c4838ad29ac9d2506b658d260da64d0a1e0a4"
	got := fmt.Sprintf("%x", hash.Sum(nil))
	if got != want {
		t.Fatalf("attack packet corpus SHA-256 %s, want %s", got, want)
	}
	t.Logf("attack packet corpus SHA-256 %s", got)
}

var optimizationAttackPacket []byte

func BenchmarkOptimizationWideAttack(b *testing.B) {
	targets := optimizationAttackTargets()
	for _, tc := range []struct {
		name  string
		build func() []byte
	}{
		{"physical", func() []byte {
			return AttackHitWideResult(1, 2, 3, 4, 5, 6, 70000, 200000, 1234, 765, 2, false)
		}},
		{"flank", func() []byte {
			return AttackHitWideFlankResult(1, 2, 3, 4, 5, 6, 70000, 200000, 1234, 765, 2, 40000)
		}},
		{"skill_single", func() []byte {
			return SkillHits(1, 3, 4, 5, 6, 1234, 765, 63, 5, 0, 1, targets[:1])
		}},
		{"skill_multi", func() []byte {
			return SkillHits(1, 3, 4, 5, 6, 1234, 765, 63, 5, 0, 13, targets[:13])
		}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				optimizationAttackPacket = tc.build()
			}
		})
	}
}
