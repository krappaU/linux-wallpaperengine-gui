// Package staticwallpaper shows still images on the desktop background
// through awww (or swww, which shares its command line). It is used while
// the animated wallpapers are paused. The image daemon draws on the
// background layer, below linux-wallpaperengine, so it can be set up before
// the engines stop and removed after they start again.
package staticwallpaper

import (
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"linux-wallpaperengine-gui/src/backend/internal/logger"
)

var candidates = []string{"awww", "swww"}

var (
	mutex  sync.Mutex
	daemon *exec.Cmd // the image daemon this package started, if any
)

// Available reports whether a supported image daemon is installed.
func Available() bool {
	return client() != ""
}

func client() string {
	for _, name := range candidates {
		if _, err := exec.LookPath(name); err != nil {
			continue
		}
		if _, err := exec.LookPath(name + "-daemon"); err != nil {
			continue
		}
		return name
	}
	return ""
}

// Show displays each image on its output (output name → image path). It
// starts the image daemon when none is running.
func Show(images map[string]string) error {
	name := client()
	if name == "" {
		return errors.New("neither awww nor swww is installed")
	}

	mutex.Lock()
	defer mutex.Unlock()

	if err := ensureDaemon(name); err != nil {
		return err
	}

	var failures []error
	for output, path := range images {
		command := exec.Command(name, "img", "--outputs", output, "--resize", "crop", "--transition-type", "none", path)
		if out, err := command.CombinedOutput(); err != nil {
			failures = append(failures, fmt.Errorf("%s img on %s: %v: %s", name, output, err, out))
		}
	}
	return errors.Join(failures...)
}

func ensureDaemon(name string) error {
	if exec.Command(name, "query").Run() == nil {
		return nil
	}

	command := exec.Command(name + "-daemon")
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		return fmt.Errorf("start %s-daemon: %w", name, err)
	}
	daemon = command
	go func() {
		_ = command.Wait()
	}()

	for attempt := 0; attempt < 50; attempt++ {
		time.Sleep(100 * time.Millisecond)
		if exec.Command(name, "query").Run() == nil {
			logger.Printf("Started %s-daemon for the paused-wallpaper image", name)
			return nil
		}
	}
	return fmt.Errorf("%s-daemon did not become ready", name)
}

// Hide stops the image daemon if this package started it. A daemon that was
// already running (the user's own background) is left as it is.
func Hide() {
	mutex.Lock()
	defer mutex.Unlock()

	if daemon == nil {
		return
	}
	name := client()
	if name != "" {
		if err := exec.Command(name, "kill").Run(); err == nil {
			daemon = nil
			return
		}
	}
	if daemon.Process != nil {
		if err := syscall.Kill(-daemon.Process.Pid, syscall.SIGTERM); err != nil {
			logger.Printf("Error stopping image daemon: %v", err)
		}
	}
	daemon = nil
}
