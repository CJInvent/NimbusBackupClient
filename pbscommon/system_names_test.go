package pbscommon

import "testing"

func TestSystemNamesAreOnlyLeftOutWhereWindowsPutsThem(t *testing.T) {
	const shadow = `\\?\GLOBALROOT\Device\HarddiskVolumeShadowCopy3\`
	for _, c := range []struct {
		selected, walked, dir, name string
		isDir, skip                 bool
	}{
		{`C:\`, shadow, shadow, "Recovery", true, true},
		{`C:`, `C:`, `C:`, "pagefile.sys", false, true},
		{`\\?\Volume{1b3b1146-4076-11e1-84aa-806e6f6e6963}\`, shadow, shadow, "hiberfil.sys", false, true},
		{"", `D:\`, `D:\`, "swapfile.sys", false, true}, // the command-line tool sets no ExcludeRoot
		{`C:\`, shadow, shadow + `Clients\Acme`, "Recovery", true, false},
		{`D:\Clients`, `D:\Clients`, `D:\Clients`, "Recovery", true, false},
		{`D:\Clients`, `D:\Clients`, `D:\Clients`, "pagefile.sys", false, false},
		{`D:\Users`, `D:\Users`, `D:\Users\amy\Documents`, "$Recycle.Bin", true, true},
		{`C:\`, shadow, shadow, "System Volume Information", true, true},
		{`C:\`, shadow, shadow, "Users", true, false},
	} {
		a := &PXARArchive{ExcludeRoot: c.selected, root: c.walked}
		if got := a.skipSystemEntry(c.dir, c.name, c.isDir); got != c.skip {
			t.Errorf("selected %q, %q in %q: skipped=%v, want %v", c.selected, c.name, c.dir, got, c.skip)
		}
	}
}
