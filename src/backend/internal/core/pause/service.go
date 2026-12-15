package pause

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"linux-wallpaperengine-gui/src/backend/internal/core/wallpaper"
	"linux-wallpaperengine-gui/src/backend/internal/logger"
	"linux-wallpaperengine-gui/src/backend/internal/platform/display"
	"linux-wallpaperengine-gui/src/backend/internal/platform/process"
	"linux-wallpaperengine-gui/src/backend/internal/platform/staticwallpaper"
)

// Pause reasons.
const (
	ReasonManual    = "manual"
	ReasonGPUMemory = "GPU memory high"
)

// Pause modes.
const (
	// ModeStatic: still images are shown and the engines are stopped, so
	// their GPU memory is released.
	ModeStatic = "static"
	// ModeFrozen: the engines are frozen with SIGSTOP (no image daemon or no
	// screenshot). The last frame stays on screen; the driver can move the
	// engines' memory out to system RAM when something needs it.
	ModeFrozen = "frozen"
)

// staticHideDelay is how long the still image stays after resuming, so the
// engines have drawn their first frames above it.
const staticHideDelay = 3 * time.Second

// State represents the pause status.
type State struct {
	Paused   bool   `json:"paused"`
	Reason   string `json:"reason,omitempty"`
	Mode     string `json:"mode,omitempty"`
	PausedAt int64  `json:"pausedAt,omitempty"`
}

// Service pauses and resumes the wallpapers.
type Service struct {
	processManager *process.Manager
	frames         func() []wallpaper.Frame

	// operation serializes Pause and Resume, which take a while.
	operation sync.Mutex

	mutex     sync.Mutex
	state     State
	onPaused  func(State)
	onResumed func()
}

// NewService creates a pause service. frames returns the screenshots of the
// running wallpapers.
func NewService(processManager *process.Manager, frames func() []wallpaper.Frame) *Service {
	return &Service{
		processManager: processManager,
		frames:         frames,
	}
}

// SetOnPaused registers a callback to be invoked when wallpapers are paused.
func (service *Service) SetOnPaused(callback func(State)) {
	service.mutex.Lock()
	service.onPaused = callback
	service.mutex.Unlock()
}

// SetOnResumed registers a callback to be invoked when wallpapers are
// resumed. It should start the wallpapers again.
func (service *Service) SetOnResumed(callback func()) {
	service.mutex.Lock()
	service.onResumed = callback
	service.mutex.Unlock()
}

// IsPaused reports whether wallpapers are paused.
func (service *Service) IsPaused() bool {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return service.state.Paused
}

// GetState returns the current pause state.
func (service *Service) GetState() State {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return service.state
}

// Pause replaces the wallpapers with still images of them and stops the
// engines. Without an image daemon or a screenshot it freezes the engines
// instead.
func (service *Service) Pause(reason string) error {
	service.operation.Lock()
	defer service.operation.Unlock()

	service.mutex.Lock()
	if service.state.Paused {
		service.mutex.Unlock()
		return nil
	}
	// Mark paused first: ApplyWallpapers checks it and must not start
	// engines while this runs.
	service.state = State{Paused: true, Reason: reason, PausedAt: time.Now().Unix()}
	service.mutex.Unlock()

	mode := ModeFrozen
	if err := service.showStillImages(); err != nil {
		logger.Printf("Cannot show still images (%v); freezing wallpapers instead", err)
		frozen := service.processManager.FreezeAll()
		logger.Printf("Paused (%s): froze %d wallpaper(s)", reason, frozen)
	} else {
		mode = ModeStatic
		service.processManager.KillAll()
		logger.Printf("Paused (%s): showing still images, wallpaper engines stopped", reason)
	}

	service.mutex.Lock()
	service.state.Mode = mode
	state := service.state
	callback := service.onPaused
	service.mutex.Unlock()

	if callback != nil {
		go callback(state)
	}
	return nil
}

// Resume starts the wallpapers again. Still images are removed once the
// engines have had time to draw.
func (service *Service) Resume() error {
	service.operation.Lock()
	defer service.operation.Unlock()

	service.mutex.Lock()
	if !service.state.Paused {
		service.mutex.Unlock()
		return nil
	}
	mode := service.state.Mode
	service.state = State{}
	callback := service.onResumed
	service.mutex.Unlock()

	if mode == ModeFrozen {
		thawed := service.processManager.ThawAll()
		logger.Printf("Resumed: continued %d wallpaper(s)", thawed)
	} else {
		logger.Printf("Resumed: starting wallpaper engines")
	}

	go func() {
		if callback != nil {
			callback()
		}
		if mode == ModeStatic {
			time.Sleep(staticHideDelay)
			if !service.IsPaused() {
				staticwallpaper.Hide()
			}
		}
	}()
	return nil
}

// Shutdown removes still images on exit. Frozen engines are left to the
// process manager, which continues them when it kills them.
func (service *Service) Shutdown() {
	staticwallpaper.Hide()
}

func (service *Service) showStillImages() error {
	if !staticwallpaper.Available() {
		return errors.New("neither awww nor swww is installed")
	}
	if service.frames == nil {
		return errors.New("no frame source")
	}
	images, err := stillImages(service.frames())
	if err != nil {
		return err
	}
	return staticwallpaper.Show(images)
}

// stillImages maps each output to an image file. A span frame is cut into
// one image per output, using the outputs' positions in the desktop layout.
func stillImages(frames []wallpaper.Frame) (map[string]string, error) {
	images := make(map[string]string)
	var geometries []display.Geometry

	for _, frame := range frames {
		if _, err := os.Stat(frame.Path); err != nil {
			logger.Printf("No screenshot yet for %v (%s)", frame.Outputs, frame.Path)
			continue
		}
		if len(frame.Outputs) == 1 {
			images[frame.Outputs[0]] = frame.Path
			continue
		}

		if geometries == nil {
			var err error
			geometries, err = display.GetScreenGeometries()
			if err != nil {
				return nil, fmt.Errorf("read screen layout: %w", err)
			}
		}
		pieces, err := cutSpan(frame, geometries, filepath.Dir(frame.Path))
		if err != nil {
			return nil, err
		}
		for output, path := range pieces {
			images[output] = path
		}
	}

	if len(images) == 0 {
		return nil, errors.New("no screenshot of the wallpapers is available")
	}
	return images, nil
}

// cutSpan turns a span screenshot into one image per output.
//
// linux-wallpaperengine does not save a span the way it is displayed: for each
// screen it writes the whole span view, scaled down to that screen's size,
// next to each other. So one copy (the one at the left edge, which belongs to
// the screen whose name sorts first) is stretched back to the size of the
// screen layout and cut at the screens' positions.
func cutSpan(frame wallpaper.Frame, geometries []display.Geometry, directory string) (map[string]string, error) {
	byName := make(map[string]display.Geometry)
	for _, geometry := range geometries {
		byName[geometry.Name] = geometry
	}
	var layout image.Rectangle
	for index, output := range frame.Outputs {
		geometry, found := byName[output]
		if !found {
			return nil, fmt.Errorf("output %s is not connected", output)
		}
		bounds := image.Rect(geometry.X, geometry.Y, geometry.X+geometry.Width, geometry.Y+geometry.Height)
		if index == 0 {
			layout = bounds
		} else {
			layout = layout.Union(bounds)
		}
	}
	if layout.Dx() == 0 || layout.Dy() == 0 {
		return nil, errors.New("empty screen layout")
	}

	file, err := os.Open(frame.Path)
	if err != nil {
		return nil, err
	}
	picture, err := png.Decode(file)
	closeErr := file.Close()
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", frame.Path, err)
	}
	if closeErr != nil {
		return nil, closeErr
	}

	// The screenshot is the layout's size, possibly scaled (display scaling).
	size := picture.Bounds()
	firstOutput := append([]string(nil), frame.Outputs...)
	sort.Strings(firstOutput)
	first := byName[firstOutput[0]]
	copyWidth := first.Width * size.Dx() / layout.Dx()
	copyHeight := first.Height * size.Dy() / layout.Dy()
	if copyWidth <= 0 || copyHeight <= 0 || copyWidth > size.Dx() || copyHeight > size.Dy() {
		return nil, errors.New("screenshot does not match the screen layout")
	}
	view := image.NewRGBA(image.Rect(0, 0, copyWidth, copyHeight))
	draw.Draw(view, view.Bounds(), picture, size.Min, draw.Src)

	pieces := make(map[string]string)
	for _, output := range frame.Outputs {
		geometry := byName[output]
		piece := stretchRegion(view,
			float64(geometry.X-layout.Min.X)/float64(layout.Dx()),
			float64(geometry.Y-layout.Min.Y)/float64(layout.Dy()),
			float64(geometry.Width)/float64(layout.Dx()),
			float64(geometry.Height)/float64(layout.Dy()),
			geometry.Width, geometry.Height)
		path := filepath.Join(directory, "still-"+output+".png")
		if err := writePNG(path, piece); err != nil {
			return nil, err
		}
		pieces[output] = path
	}
	return pieces, nil
}

// stretchRegion samples the region of source starting at (left, top) with the
// given width and height, all as fractions of source's size, into a new
// width×height image with bilinear filtering.
func stretchRegion(source *image.RGBA, left, top, regionWidth, regionHeight float64, width, height int) *image.RGBA {
	result := image.NewRGBA(image.Rect(0, 0, width, height))
	sourceWidth := source.Bounds().Dx()
	sourceHeight := source.Bounds().Dy()

	clamp := func(value, limit int) int {
		if value < 0 {
			return 0
		}
		if value >= limit {
			return limit - 1
		}
		return value
	}

	for y := 0; y < height; y++ {
		sourceY := (top+(float64(y)+0.5)/float64(height)*regionHeight)*float64(sourceHeight) - 0.5
		y0 := int(math.Floor(sourceY))
		weightY := sourceY - float64(y0)
		row0 := clamp(y0, sourceHeight) * source.Stride
		row1 := clamp(y0+1, sourceHeight) * source.Stride
		for x := 0; x < width; x++ {
			sourceX := (left+(float64(x)+0.5)/float64(width)*regionWidth)*float64(sourceWidth) - 0.5
			x0 := int(math.Floor(sourceX))
			weightX := sourceX - float64(x0)
			column0 := clamp(x0, sourceWidth) * 4
			column1 := clamp(x0+1, sourceWidth) * 4
			target := y*result.Stride + x*4
			for channel := 0; channel < 4; channel++ {
				top := float64(source.Pix[row0+column0+channel])*(1-weightX) + float64(source.Pix[row0+column1+channel])*weightX
				bottom := float64(source.Pix[row1+column0+channel])*(1-weightX) + float64(source.Pix[row1+column1+channel])*weightX
				result.Pix[target+channel] = uint8(top*(1-weightY) + bottom*weightY + 0.5)
			}
		}
	}
	return result
}

func writePNG(path string, picture image.Image) error {
	temporary := path + ".tmp"
	file, err := os.Create(temporary)
	if err != nil {
		return err
	}
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(file, picture); err != nil {
		_ = file.Close()
		_ = os.Remove(temporary)
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(temporary)
		return err
	}
	return os.Rename(temporary, path)
}
