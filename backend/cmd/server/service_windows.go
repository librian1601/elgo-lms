package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"golang.org/x/sys/windows/svc"
)

const (
	// serviceName is the name under which deploy/install.ps1 registers the
	// service.
	serviceName = "elgo-lms"
	logDir      = "logs"
	maxLogSize  = 20 << 20
)

// runService serves as a Windows service if the service manager started this
// process. A service has no console, so its log, with the setup token of a new
// installation, goes to logs\elgo-lms.log in the data directory.
func runService() (isService bool, err error) {
	if isService, err = svc.IsWindowsService(); err != nil || !isService {
		return isService, err
	}
	if err = os.MkdirAll(logDir, 0o750); err != nil {
		return true, fmt.Errorf("create the log directory: %w", err)
	}
	log, err := openLogFile(filepath.Join(logDir, "elgo-lms.log"), maxLogSize)
	if err != nil {
		return true, err
	}
	defer func() { err = errors.Join(err, log.Close()) }()
	// A crash is reported by the runtime itself, past the log.
	crash, err := os.OpenFile(filepath.Join(logDir, "crash.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return true, fmt.Errorf("open the crash log: %w", err)
	}
	defer func() { err = errors.Join(err, crash.Close()) }()
	if err = debug.SetCrashOutput(crash, debug.CrashOptions{}); err != nil {
		return true, fmt.Errorf("open the crash log: %w", err)
	}
	slog.SetDefault(newLogger("", log))
	return true, svc.Run(serviceName, &service{log: log})
}

// service answers the service manager.
type service struct{ log *logFile }

// Execute implements svc.Handler. A server that ends by itself reports a
// failure, upon which the service manager starts it again.
func (s *service) Execute(_ []string, requests <-chan svc.ChangeRequest, changes chan<- svc.Status) (specific bool, exitCode uint32) {
	changes <- svc.Status{State: svc.StartPending}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- run(ctx, s.log) }()
	changes <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}

	for {
		select {
		case err := <-finished:
			changes <- svc.Status{State: svc.StopPending}
			if err != nil {
				slog.Error("server stopped", slog.Any("error", err))
				return true, 1
			}
			return false, 0
		case request := <-requests:
			switch request.Cmd {
			case svc.Interrogate:
				changes <- request.CurrentStatus
			case svc.Stop, svc.Shutdown:
				// Longer than the server takes to finish the running requests.
				changes <- svc.Status{State: svc.StopPending, WaitHint: uint32(2 * shutdownTimeout / time.Millisecond)}
				cancel()
			}
		}
	}
}
