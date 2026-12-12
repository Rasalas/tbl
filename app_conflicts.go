package main

import (
	"errors"
	"fmt"
	"os"
)

var errExternalFileConflict = errors.New("file changed on disk")

type FileState struct {
	Exists      bool  `json:"exists"`
	Size        int64 `json:"size"`
	ModTimeUnix int64 `json:"modTimeUnix"`
}

type FileConflictState struct {
	Changed bool   `json:"changed"`
	Message string `json:"message"`
}

func captureFileState(path string) (FileState, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return FileState{Exists: false}, nil
	}
	if err != nil {
		return FileState{}, err
	}

	return FileState{
		Exists:      true,
		Size:        info.Size(),
		ModTimeUnix: info.ModTime().UnixNano(),
	}, nil
}

func (a *App) refreshLoadedFileState() {
	if a.filename == "" {
		a.loadedFileState = FileState{}
		return
	}

	state, err := captureFileState(a.filename)
	if err != nil {
		return
	}
	a.loadedFileState = state
}

func fileStateChanged(previous, current FileState) bool {
	if previous.Exists != current.Exists {
		return true
	}
	if !previous.Exists {
		return false
	}
	return previous.Size != current.Size || previous.ModTimeUnix != current.ModTimeUnix
}

func (a *App) GetFileConflictState() FileConflictState {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.fileConflictState()
}
func (a *App) fileConflictState() FileConflictState {
	if a.filename == "" {
		return FileConflictState{}
	}

	current, err := captureFileState(a.filename)
	if err != nil {
		return FileConflictState{
			Changed: true,
			Message: fmt.Sprintf("Dateistatus konnte nicht geprüft werden: %v", err),
		}
	}
	if !fileStateChanged(a.loadedFileState, current) {
		return FileConflictState{}
	}

	if !current.Exists {
		return FileConflictState{
			Changed: true,
			Message: "Die geöffnete Datei wurde außerhalb der App gelöscht oder verschoben.",
		}
	}

	return FileConflictState{
		Changed: true,
		Message: "Die geöffnete Datei wurde außerhalb der App geändert.",
	}
}

func (a *App) ensureFileConflictFree() error {
	conflict := a.fileConflictState()
	if conflict.Changed {
		return fmt.Errorf("%w: %s", errExternalFileConflict, conflict.Message)
	}
	return nil
}
