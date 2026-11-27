package common

import (
	"errors"
	"fmt"
	"os"
	"runtime/pprof"
	"time"

	"github.com/shirou/gopsutil/cpu"
)

// Monitor periodically checks CPU usage and writes a pprof profile when usage exceeds the threshold.
func Monitor() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for ; ; <-ticker.C {
		percent, err := cpu.Percent(time.Second, false)
		if err != nil {
			SysError(LogText("failed to sample CPU usage: %s", err.Error()))
			continue
		}
		if len(percent) == 0 || percent[0] <= 80 {
			continue
		}
		SysLog(LogText("cpu usage too high"))
		if err := writeCPUProfile("pprof", 10*time.Second); err != nil {
			SysError(LogText("failed to record CPU profile: %s", err.Error()))
		}
	}
}

func writeCPUProfile(dir string, duration time.Duration) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, fmt.Sprintf("cpu-%s-*.pprof", time.Now().Format("20060102150405")))
	if err != nil {
		return err
	}
	if err := pprof.StartCPUProfile(file); err != nil {
		return errors.Join(err, file.Close(), os.Remove(file.Name()))
	}
	time.Sleep(duration)
	pprof.StopCPUProfile()
	return file.Close()
}
