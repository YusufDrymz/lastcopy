// Package check answers one question: if this drive were erased, what would be
// gone for good?
package check

import (
	"time"

	"github.com/YusufDrymz/lastcopy/internal/catalog"
	"github.com/YusufDrymz/lastcopy/internal/scan"
	"github.com/YusufDrymz/lastcopy/internal/volume"
)

type Status string

const (
	OnlyHere    Status = "only_here"
	Copied      Status = "copied"       // same content read from a place that is attached now
	OfflineCopy Status = "offline_copy" // same content on a remembered drive that is not attached
	LikelyCopy  Status = "likely_copy"  // quick mode: size and first bytes match, rest not read
	Unverified  Status = "unverified"   // could not be read, or changed while reading
	Empty       Status = "empty"
)

type Request struct {
	Source string   `json:"source"`
	Places []string `json:"places"` // folders, drives or Takeout archives
	Drives []int64  `json:"drives"` // remembered drives
	Quick  bool     `json:"quick"`
	Photos bool     `json:"photos"` // look for smaller versions of missing photos
}

type File struct {
	Rel     string    `json:"rel"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
	Kind    Kind      `json:"kind"`
	Status  Status    `json:"status"`
	Copy    *Copy     `json:"copy,omitempty"`
	Similar *Similar  `json:"similar,omitempty"`
	Detail  string    `json:"detail,omitempty"`

	path string
}

// Path is the absolute location on the drive being checked.
func (f *File) Path() string { return f.path }

type Copy struct {
	Place int    `json:"place"` // index into Result.Places
	Path  string `json:"path"`
	Inner string `json:"inner,omitempty"` // name inside an archive

	// How the file that holds the copy looked when it was read.
	size int64
	mod  time.Time
}

// Similar is a lookalike photo. It never counts as a copy.
type Similar struct {
	Copy
	Width        int `json:"width"`
	Height       int `json:"height"`
	SourceWidth  int `json:"sourceWidth"`
	SourceHeight int `json:"sourceHeight"`
}

type Place struct {
	Name     string         `json:"name"`
	Path     string         `json:"path,omitempty"`
	Drive    *catalog.Drive `json:"drive,omitempty"`
	SameDisk bool           `json:"sameDisk"` // fine for deleting a folder, not for erasing the disk
	Unsure   bool           `json:"unsure"`   // could not tell whether it is separate hardware
	Files    int            `json:"files"`
	Bytes    int64          `json:"bytes"`
	Issues   []scan.Issue   `json:"issues,omitempty"`

	vol volume.Volume
}

type RejectReason string

const (
	InsideSource RejectReason = "inside_source"
	OnSameDisk   RejectReason = "same_disk"
	SameDrive    RejectReason = "same_drive"
	NoAccess     RejectReason = "no_access"
)

// Rejection is a place that must not be used as evidence.
type Rejection struct {
	Name   string       `json:"name"`
	Path   string       `json:"path,omitempty"`
	Drive  int64        `json:"drive,omitempty"`
	Reason RejectReason `json:"reason"`
	Detail string       `json:"detail,omitempty"`
}

type Target struct {
	Path   string        `json:"path"`
	Name   string        `json:"name"`
	Whole  bool          `json:"whole"` // a complete drive rather than a folder on it
	Volume volume.Volume `json:"volume"`
}

type Count struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

type Result struct {
	ID         string           `json:"id"`
	Target     Target           `json:"target"`
	Places     []Place          `json:"places"`
	Rejected   []Rejection      `json:"rejected"`
	Files      []File           `json:"-"`
	Issues     []scan.Issue     `json:"issues"`
	Links      int              `json:"links"`
	Forks      int              `json:"forks"`  // files with a Mac resource fork
	Reused     int64            `json:"reused"` // hashes taken from an earlier run
	Ignored    map[string]int   `json:"ignored"`
	Counts     map[Status]Count `json:"counts"`
	Verdict    Verdict          `json:"verdict"`
	Reasons    []Reason         `json:"reasons"`
	Quick      bool             `json:"quick"`
	StartedAt  time.Time        `json:"startedAt"`
	FinishedAt time.Time        `json:"finishedAt"`
}
