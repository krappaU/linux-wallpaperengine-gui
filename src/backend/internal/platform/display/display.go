package display

import (
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Geometry is a connected screen's position and size in the desktop layout.
type Geometry struct {
	Name   string
	X      int
	Y      int
	Width  int
	Height int
}

var xrandrGeometry = regexp.MustCompile(`^(\S+) connected (?:primary )?(\d+)x(\d+)\+(\d+)\+(\d+)`)

// GetScreenGeometries returns the position and size of every connected,
// active screen, as reported by xrandr.
func GetScreenGeometries() ([]Geometry, error) {
	out, err := exec.Command("xrandr", "--query").Output()
	if err != nil {
		return nil, err
	}
	return parseGeometries(string(out)), nil
}

func parseGeometries(output string) []Geometry {
	var geometries []Geometry
	for _, line := range strings.Split(output, "\n") {
		match := xrandrGeometry.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		numbers := make([]int, 4)
		for index := range numbers {
			numbers[index], _ = strconv.Atoi(match[index+2])
		}
		geometries = append(geometries, Geometry{
			Name: match[1], Width: numbers[0], Height: numbers[1], X: numbers[2], Y: numbers[3],
		})
	}
	return geometries
}

func GetScreens() ([]string, error) {
	out, err := exec.Command("xrandr", "--query").Output()
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(out), "\n")
	var screens []string
	for _, line := range lines {
		if strings.Contains(line, " connected") {
			parts := strings.Split(line, " ")
			if len(parts) > 0 {
				screens = append(screens, parts[0])
			}
		}
	}

	return screens, nil
}

func StartWatcher(callback func()) {
	go func() {
		lastScreens, _ := GetScreens()
		for {
			time.Sleep(2 * time.Second)
			currentScreens, err := GetScreens()
			if err != nil {
				continue
			}

			if !equal(lastScreens, currentScreens) {
				lastScreens = currentScreens
				callback()
			}
		}
	}()
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
