package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// exchangeRun is what one finished backup held, as far as clearing the
// Exchange logs is concerned.
type exchangeRun struct {
	Machine        bool          // a disk image, else folders
	VSS            bool          // folders: read from a shadow copy
	Outcome        BackupOutcome // folders only; the image engine reports none
	WriterFailures []string      // VSS writers that failed during the run
	Disks          []string      // image: \\\\.\PhysicalDriveN
	Volumes        []string      // image: the drive letters on those disks ("D:")
	Dirs           []string      // folders
	Excludes       []string
}

// holds answers nil when the backup contains every Exchange database and its
// logs, consistently. Clearing the logs after any other backup throws away the
// only copy of the mail since the last one that did: any successful backup, of
// any folder, used to be enough.
func (r exchangeRun) holds(paths []string) error {
	if len(paths) == 0 {
		return errors.New("the databases on this server could not be listed")
	}
	if len(r.WriterFailures) > 0 {
		return fmt.Errorf("a snapshot writer failed (%s)", strings.Join(r.WriterFailures, ", "))
	}
	if !r.Machine {
		if !r.VSS {
			return errors.New("the backup did not use a shadow copy, so its database files are not consistent")
		}
		if r.Outcome != OutcomeVerifiedSuccess {
			return errors.New("the backup left files out")
		}
		if len(r.Excludes) > 0 {
			return errors.New("the backup has exclusions, which may cover the databases")
		}
	}
	for _, p := range paths {
		if !r.contains(p) {
			return fmt.Errorf("the backup does not contain %s", p)
		}
	}
	return nil
}

func (r exchangeRun) contains(path string) bool {
	p := strings.ToLower(strings.ReplaceAll(path, "/", `\`))
	if len(p) < 3 || p[1] != ':' || p[2] != '\\' {
		return false
	}
	if r.Machine {
		return slices.ContainsFunc(r.Volumes, func(v string) bool {
			return strings.EqualFold(strings.TrimRight(v, `:\`), p[:1])
		})
	}
	return slices.ContainsFunc(r.Dirs, func(d string) bool {
		d = strings.TrimRight(strings.ToLower(strings.ReplaceAll(d, "/", `\`)), `\`)
		return d != "" && (p == d || strings.HasPrefix(p, d+`\`))
	})
}

// exchangeVolumes is the drive letters those paths are on, for diskshadow.
func exchangeVolumes(paths []string) []string {
	var vols []string
	for _, p := range paths {
		if v := strings.ToUpper(p[:2]); !slices.Contains(vols, v) {
			vols = append(vols, v)
		}
	}
	return vols
}
