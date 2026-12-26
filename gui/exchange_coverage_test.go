package main

import "testing"

// Clearing the Exchange logs is allowed only after a backup that contains the
// databases (C4-06).
func TestExchangeLogsClearedOnlyWhenTheBackupHoldsTheDatabases(t *testing.T) {
	paths := []string{`D:\ExchangeDB\DB01\DB01.edb`, `E:\ExchangeLogs\DB01`}
	image := func(vols ...string) exchangeRun { return exchangeRun{Machine: true, Volumes: vols} }
	folders := func(dirs ...string) exchangeRun {
		return exchangeRun{VSS: true, Outcome: OutcomeVerifiedSuccess, Dirs: dirs}
	}
	both := folders(`d:\ExchangeDB\`, `E:\`)
	with := func(r exchangeRun, change func(*exchangeRun)) exchangeRun { change(&r); return r }
	for name, c := range map[string]struct {
		run  exchangeRun
		ok   bool
		none bool
	}{
		"image of both disks":           {run: image("C:", "D:", "E:"), ok: true},
		"image without the log disk":    {run: image("C:", "D:")},
		"image, a writer failed":        {run: with(image("D:", "E:"), func(r *exchangeRun) { r.WriterFailures = []string{"Microsoft Exchange Writer"} })},
		"databases cannot be listed":    {run: image("D:", "E:"), none: true},
		"any other folder":              {run: folders(`C:\Temp`)},
		"both folders":                  {run: both, ok: true},
		"a folder whose name starts so": {run: folders(`D:\Exchange`, `E:\`)},
		"without a shadow copy":         {run: with(both, func(r *exchangeRun) { r.VSS = false })},
		"files left out":                {run: with(both, func(r *exchangeRun) { r.Outcome = OutcomeSuccessWithExclusions })},
		"with exclusions":               {run: with(both, func(r *exchangeRun) { r.Excludes = []string{"*.edb"} })},
	} {
		p := paths
		if c.none {
			p = nil
		}
		if err := c.run.holds(p); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	if v := exchangeVolumes(paths); len(v) != 2 || v[0] != "D:" || v[1] != "E:" {
		t.Errorf("volumes %v", v)
	}
}
