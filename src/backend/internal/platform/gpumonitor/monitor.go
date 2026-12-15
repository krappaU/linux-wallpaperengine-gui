// Package gpumonitor pauses the wallpapers while GPU memory (VRAM) is nearly
// full and resumes them once there is room.
//
// The decision uses VRAM load as it would be with the wallpapers running:
//
//	running:          load = VRAM in use + wallpaper memory the driver moved out to system RAM
//	paused (stopped): load = VRAM in use + the wallpapers' memory recorded when pausing
//	paused (frozen):  load = VRAM in use + wallpaper memory moved out to system RAM
//
// Pausing does not change that number, so pausing cannot make the room that
// would resume the wallpapers and start a pause/resume loop.
//
//   - load >= threshold:                                    pause
//   - load <  threshold - resumeMargin for resumeDelay:     resume
//   - in between:                                           leave as it is
package gpumonitor

import (
	"fmt"
	"sync"
	"time"

	"linux-wallpaperengine-gui/src/backend/internal/config"
	"linux-wallpaperengine-gui/src/backend/internal/core/pause"
	"linux-wallpaperengine-gui/src/backend/internal/logger"
	"linux-wallpaperengine-gui/src/backend/internal/platform/gpumem"
	"linux-wallpaperengine-gui/src/backend/internal/platform/notification"
)

const (
	pollInterval     = 2 * time.Second
	defaultThreshold = 80.0
	// resumeMargin is how many percentage points below the threshold the load
	// must be before resuming.
	resumeMargin = 10.0
	// resumeDelay is how long the load must stay below the resume level.
	resumeDelay = 10 * time.Second
	// minEngineAge keeps a wallpaper running until it has drawn its first
	// frames and saved its screenshot.
	minEngineAge = 5 * time.Second
)

// Monitor watches GPU memory usage and triggers pause/resume.
type Monitor struct {
	pauseService *pause.Service

	mutex             sync.Mutex
	stopChannel       chan struct{}
	pausedByMonitor   bool
	wallpaperMiB      uint64
	belowSince        time.Time
	unavailableLogged bool
}

// NewMonitor creates a new GPU memory monitor.
func NewMonitor(pauseService *pause.Service) *Monitor {
	return &Monitor{pauseService: pauseService}
}

// Start begins monitoring GPU memory.
func (monitor *Monitor) Start() {
	monitor.mutex.Lock()
	defer monitor.mutex.Unlock()
	if monitor.stopChannel != nil {
		return
	}
	monitor.stopChannel = make(chan struct{})
	go monitor.monitorLoop(monitor.stopChannel)
}

// Stop stops monitoring. Safe to call more than once.
func (monitor *Monitor) Stop() {
	monitor.mutex.Lock()
	defer monitor.mutex.Unlock()
	if monitor.stopChannel == nil {
		return
	}
	close(monitor.stopChannel)
	monitor.stopChannel = nil
}

func (monitor *Monitor) monitorLoop(stopChannel chan struct{}) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			monitor.check()
		case <-stopChannel:
			return
		}
	}
}

// check runs on the monitor goroutine only, so the fields it reads and
// writes are not changed concurrently; the mutex guards them for Start/Stop.
func (monitor *Monitor) check() {
	appConfig, err := config.ReadConfig()
	if err != nil {
		logger.Printf("GPU memory monitor: failed to read config: %v", err)
		return
	}

	monitor.mutex.Lock()
	pausedByMonitor := monitor.pausedByMonitor
	monitor.mutex.Unlock()

	enabled := appConfig.GpuMemoryPauseEnabled != nil && *appConfig.GpuMemoryPauseEnabled
	if !enabled {
		if pausedByMonitor {
			monitor.resume("GPU memory pause was disabled")
		}
		return
	}

	servicePaused := monitor.pauseService.IsPaused()
	if pausedByMonitor && !servicePaused {
		// Resumed by the user from the tray.
		monitor.setPaused(false, 0)
		pausedByMonitor = false
	}
	if !pausedByMonitor && servicePaused {
		// A manual pause lasts until the user resumes it.
		return
	}

	sample := gpumem.Usage()
	if !sample.Available || sample.TotalMiB == 0 {
		monitor.mutex.Lock()
		if !monitor.unavailableLogged {
			logger.Printf("GPU memory sampling not available; GPU memory pause is inactive")
			monitor.unavailableLogged = true
		}
		monitor.mutex.Unlock()
		return
	}

	threshold := appConfig.GpuMemoryPauseThreshold
	if threshold <= 0 {
		threshold = defaultThreshold
	}

	engines := gpumem.Engines()
	load := sample.UsedMiB + engines.EvictedMiB
	if pausedByMonitor && engines.Count == 0 {
		monitor.mutex.Lock()
		load = sample.UsedMiB + monitor.wallpaperMiB
		monitor.mutex.Unlock()
	}
	percent := 100 * float64(load) / float64(sample.TotalMiB)
	description := fmt.Sprintf("VRAM load %.0f%% (%d MiB used + %d MiB of wallpapers, of %d MiB)",
		percent, sample.UsedMiB, load-sample.UsedMiB, sample.TotalMiB)

	if !pausedByMonitor {
		if percent < threshold || engines.Count == 0 || engines.YoungestAge < minEngineAge {
			return
		}
		wallpaperMiB := engines.ResidentMiB + engines.EvictedMiB
		logger.Printf("GPU memory monitor: pausing wallpapers: %s", description)
		if err := monitor.pauseService.Pause(pause.ReasonGPUMemory); err != nil {
			logger.Printf("Failed to pause wallpapers: %v", err)
			return
		}
		monitor.setPaused(true, wallpaperMiB)
		notification.Warn("Wallpapers paused", fmt.Sprintf("GPU memory at %.0f%%", percent))
		return
	}

	if percent >= threshold-resumeMargin {
		monitor.mutex.Lock()
		monitor.belowSince = time.Time{}
		monitor.mutex.Unlock()
		return
	}

	monitor.mutex.Lock()
	if monitor.belowSince.IsZero() {
		monitor.belowSince = time.Now()
	}
	waited := time.Since(monitor.belowSince)
	monitor.mutex.Unlock()
	if waited < resumeDelay {
		return
	}

	logger.Printf("GPU memory monitor: resuming wallpapers: %s", description)
	monitor.resume(fmt.Sprintf("GPU memory at %.0f%%", percent))
}

func (monitor *Monitor) resume(message string) {
	if err := monitor.pauseService.Resume(); err != nil {
		logger.Printf("Failed to resume wallpapers: %v", err)
		return
	}
	monitor.setPaused(false, 0)
	notification.Toast("Wallpapers resumed", message)
}

func (monitor *Monitor) setPaused(paused bool, wallpaperMiB uint64) {
	monitor.mutex.Lock()
	monitor.pausedByMonitor = paused
	monitor.wallpaperMiB = wallpaperMiB
	monitor.belowSince = time.Time{}
	monitor.mutex.Unlock()
}
