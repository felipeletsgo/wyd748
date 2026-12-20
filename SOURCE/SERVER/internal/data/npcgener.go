package data

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"wydgo/internal/model"
)

// LoadNPCGener reads the traditional TMSrv generator format. Effective indices
// follow section order for public and whole-file loads. Explicit selections
// require unique bracketed labels, including zero. #* disables a section.
func LoadNPCGener(path string) ([]model.NPCGener, error) {
	return loadNPCGener(path, false)
}

var publicGeneratorArea = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// LoadChannelNPCGener loads the base population and the listed public areas.
// A standalone file works without an area manifest. Disabled records keep
// their position in the full list and preserve the source coordinates.
func LoadChannelNPCGener(path string) ([]model.NPCGener, error) {
	generators, err := loadNPCGener(path, true)
	if err != nil || filepath.Base(path) != "NPCGener.txt" {
		return generators, err
	}
	areaRoot := filepath.Join(filepath.Dir(path), "areas")
	manifestPath := filepath.Join(areaRoot, "index.txt")
	manifest, err := os.ReadFile(manifestPath)
	if os.IsNotExist(err) {
		return generators, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read public generator area index: %w", err)
	}
	seen := make(map[string]struct{})
	for i, line := range strings.Split(string(manifest), "\n") {
		area := strings.TrimSpace(line)
		if area == "" || strings.HasPrefix(area, "#") {
			continue
		}
		if !publicGeneratorArea.MatchString(area) {
			return nil, fmt.Errorf("%s:%d: invalid public generator area %q", manifestPath, i+1, area)
		}
		if _, duplicate := seen[area]; duplicate {
			return nil, fmt.Errorf("%s:%d: duplicate public generator area %q", manifestPath, i+1, area)
		}
		seen[area] = struct{}{}
		areaPath := filepath.Join(areaRoot, area, "NPCGener.txt")
		groups, err := loadNPCGener(areaPath, true)
		if err != nil {
			return nil, fmt.Errorf("load public generator area %s: %w", areaPath, err)
		}
		for j := range groups {
			groups[j].Index = len(generators) + j
		}
		generators = append(generators, groups...)
	}
	return generators, nil
}

func loadNPCGener(path string, disableOutsideTerrain bool) ([]model.NPCGener, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []model.NPCGener
	var cur *model.NPCGener
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024), 1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if strings.HasPrefix(line, "#") {
			out = append(out, model.NPCGener{
				Index: len(out), Label: generatorLabel(line), Enabled: !strings.HasPrefix(line, "#*"),
				MinuteGenerate: -1, MaxNumMob: 1,
			})
			cur = &out[len(out)-1]
			continue
		}
		if cur == nil {
			continue // TMSrv also ignores text before the first section.
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key, value := fields[0], fields[1]
		if err := setGenerFieldValue(cur, key, value, !disableOutsideTerrain); err != nil {
			return nil, fmt.Errorf("NPCGener %s:%d: %w", path, lineNo, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		g := &out[i]
		if !g.Enabled {
			continue
		}
		if disableOutsideTerrain {
			for _, point := range g.Segments {
				if int(point.X) >= model.TerrainWidth || int(point.Y) >= model.TerrainHeight || point.X != 0 && point.Y != 0 && !model.ClientFieldAvailable(point.X, point.Y) {
					log.Printf("NPCGener %s: disabled group %d (%s): route (%d,%d) outside installed terrain", path, g.Index, g.Leader, point.X, point.Y)
					g.Enabled = false
					break
				}
			}
			if !g.Enabled {
				continue
			}
		}
		if g.Leader == "" || g.Leader == "0" {
			return nil, fmt.Errorf("NPCGener %s: group %d has no valid Leader", path, g.Index)
		}
		if g.MaxNumMob <= 0 {
			if disableOutsideTerrain {
				log.Printf("NPCGener %s: disabled group %d (%s): nonpositive capacity %d", path, g.Index, g.Leader, g.MaxNumMob)
				g.Enabled = false // Nonpositive capacity cannot admit a live group.
				continue
			}
			return nil, fmt.Errorf("NPCGener %s: group %d MaxNumMob must be positive", path, g.Index)
		}
		if g.Segments[0].X == 0 || g.Segments[0].Y == 0 {
			return nil, fmt.Errorf("NPCGener %s: group %d requires StartX and StartY", path, g.Index)
		}
		if g.MinGroup < 0 || g.MaxGroup < 0 {
			return nil, fmt.Errorf("NPCGener %s: group %d requires nonnegative MinGroup and MaxGroup", path, g.Index)
		}
		// One TMSrv generator minute corresponds to twelve seconds.
		if g.MinuteGenerate < -1 || int64(g.MinuteGenerate) > (1<<63-1)/int64(12*time.Second) {
			return nil, fmt.Errorf("NPCGener %s: group %d invalid MinuteGenerate %d", path, g.Index, g.MinuteGenerate)
		}
		for segment, point := range g.Segments {
			if point.Wait < -1 || int64(point.Wait) > (1<<63-1)/int64(time.Second) {
				return nil, fmt.Errorf("NPCGener %s: group %d segment %d invalid wait %d", path, g.Index, segment, point.Wait)
			}
		}
		if g.Follower == "" || g.Follower == "0" {
			g.Follower = g.Leader
		}
		if g.MaxGroup < g.MinGroup {
			// Hand-edited files may put the ceiling below the floor. Preserve
			// boot compatibility by normalizing to a fixed-size group.
			g.MaxGroup = g.MinGroup
		}
	}
	return out, nil
}

func setGenerField(g *model.NPCGener, key, value string) error {
	return setGenerFieldValue(g, key, value, true)
}

func setGenerFieldValue(g *model.NPCGener, key, value string, strictTerrain bool) error {
	switch key {
	case "Leader:":
		g.Leader = value
		return nil
	case "Follower:":
		g.Follower = value
		return nil
	}
	if strings.HasSuffix(key, "Action:") {
		if idx, ok := generSegmentIndex(key); ok {
			g.Segments[idx].Action = value
		}
		return nil
	}

	// Ignore unknown keys before integer parsing, including malformed comments.
	// Recognized keys with malformed values remain errors.
	seg, isSeg := generSegmentIndex(key)
	isSegInt := isSeg && (strings.HasSuffix(key, "X:") || strings.HasSuffix(key, "Y:") ||
		strings.HasSuffix(key, "Range:") || strings.HasSuffix(key, "Wait:"))
	switch key {
	case "MinuteGenerate:", "RespawnSeconds:", "MaxNumMob:", "MinGroup:", "MaxGroup:", "RouteType:", "Formation:":
	default:
		if !isSegInt {
			return nil // Ignore unknown lines.
		}
	}

	n, err := strconv.Atoi(value)
	if err != nil {
		return fmt.Errorf("%s expects an integer, received %q", key, value)
	}
	switch key {
	case "MinuteGenerate:":
		g.MinuteGenerate = n
	case "RespawnSeconds:":
		if n < 0 || int64(n) > int64((1<<63-1)/time.Second) {
			return fmt.Errorf("%s invalid duration: %d", key, n)
		}
		g.RespawnSeconds = n
	case "MaxNumMob:":
		g.MaxNumMob = n
	case "MinGroup:":
		g.MinGroup = n
	case "MaxGroup:":
		g.MaxGroup = n
	case "RouteType:":
		g.RouteType = n
	case "Formation:":
		g.Formation = n
	default: // Integer segment field; seg was resolved above.
		switch {
		case strings.HasSuffix(key, "X:"):
			if n <= 0 || n > 65535 || strictTerrain && n >= model.TerrainWidth {
				return fmt.Errorf("%s outside supported coordinates: %d", key, n)
			}
			g.Segments[seg].X = uint16(n)
		case strings.HasSuffix(key, "Y:"):
			if n <= 0 || n > 65535 || strictTerrain && n >= model.TerrainHeight {
				return fmt.Errorf("%s outside supported coordinates: %d", key, n)
			}
			g.Segments[seg].Y = uint16(n)
		case strings.HasSuffix(key, "Range:"):
			if n < 0 || n > 65535 {
				return fmt.Errorf("%s invalid value: %d", key, n)
			}
			g.Segments[seg].Range = uint16(n)
		case strings.HasSuffix(key, "Wait:"):
			g.Segments[seg].Wait = n
		}
	}
	return nil
}

func generSegmentIndex(key string) (int, bool) {
	switch {
	case strings.HasPrefix(key, "Start"):
		return 0, true
	case strings.HasPrefix(key, "Segment1"):
		return 1, true
	case strings.HasPrefix(key, "Segment2"):
		return 2, true
	case strings.HasPrefix(key, "Segment3"):
		return 3, true
	case strings.HasPrefix(key, "Dest"):
		return 4, true
	default:
		return 0, false
	}
}

// Invalid labels cannot alias a valid zero selection.
func generatorLabel(line string) int {
	header, _, _ := strings.Cut(line, "//")
	if strings.Count(header, "[") != 1 || strings.Count(header, "]") != 1 {
		return -1
	}
	open, end := strings.IndexByte(header, '['), strings.IndexByte(header, ']')
	if end <= open+1 {
		return -1
	}
	raw := strings.TrimSpace(header[open+1 : end])
	for _, c := range raw {
		if c < '0' || c > '9' {
			return -1
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return -1
	}
	return n
}
