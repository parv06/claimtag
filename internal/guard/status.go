package guard

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
)

// DefaultStatus is where a guard started by systemd writes its status.
const DefaultStatus = "/run/claimtag-guard/status.json"

// Status is what the status file holds.
type Status struct {
	PID           int    `json:"pid"`
	Mode          string `json:"mode"`
	Since         string `json:"since"`
	Files         int64  `json:"files"`
	Folders       int64  `json:"folders"`
	ProcessEvents bool   `json:"process_events"`
	Log           string `json:"log"`
	Asked         int64  `json:"asked"`
	Denied        int64  `json:"denied"`
	NotAll        bool   `json:"not_all,omitempty"`
	// Watched says that the guard is told at once what appears in the
	// folders. Late counts questions that were answered with no because
	// the program that asked could not be identified in time.
	Watched bool  `json:"watched"`
	Late    int64 `json:"late,omitempty"`
}

// ReadStatus reads the status file of a running guard. It gives an error
// when there is none or when the guard that wrote it is gone.
func ReadStatus(path string) (*Status, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Status
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	if s.PID <= 0 {
		return nil, errors.New("the status file names no process")
	}
	if _, err := os.Stat("/proc/" + strconv.Itoa(s.PID)); err != nil {
		return nil, errors.New("the guard that wrote the status file is no longer running")
	}
	return &s, nil
}
