package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
)

// logFile is the log of a server without a console, the Windows service. Once
// it is full, it becomes <name>.1, replacing the previous one, so that the log
// never takes more than twice maxSize.
type logFile struct {
	mu      sync.Mutex
	name    string
	maxSize int64
	file    *os.File
	size    int64
}

func openLogFile(name string, maxSize int64) (*logFile, error) {
	l := &logFile{name: name, maxSize: maxSize}
	if err := l.open(); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *logFile) open() error {
	// It may hold the setup token.
	file, err := os.OpenFile(l.name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open the log: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		return errors.Join(fmt.Errorf("open the log: %w", err), file.Close())
	}
	l.file, l.size = file, info.Size()
	return nil
}

// Write implements io.Writer.
func (l *logFile) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return 0, fs.ErrClosed
	}
	if l.size > 0 && l.size+int64(len(p)) > l.maxSize {
		if err := l.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := l.file.Write(p)
	l.size += int64(n)
	return n, err
}

// rotate goes on with the full file if it cannot be renamed, for example while
// someone reads it on Windows: a log that grows is better than none.
func (l *logFile) rotate() error {
	err := l.file.Close()
	l.file = nil
	if err != nil {
		return fmt.Errorf("close the log: %w", err)
	}
	renameErr := os.Rename(l.name, l.name+".1")
	if err = l.open(); err != nil {
		return errors.Join(err, renameErr)
	}
	if renameErr != nil {
		l.size = 0 // try again after another maxSize
	}
	return nil
}

// Close ends the log. Later writes fail.
func (l *logFile) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}
