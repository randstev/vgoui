package platform

import (
	"reflect"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestAtspiPath(t *testing.T) {
	win, id, ok := atspiParse(atspiPathOf(0x400001, 0xFEDCBA9876543210))
	if win != 0x400001 || id != 0xFEDCBA9876543210 || !ok {
		t.Fatal(win, id, ok)
	}
	for _, p := range []dbus.ObjectPath{atspiRoot, atspiNull, atspiPath + "w1", atspiPath + "wz_1", "/w1_1"} {
		if _, _, ok := atspiParse(p); ok {
			t.Error(p)
		}
	}
}

func TestAtspiTextChange(t *testing.T) {
	for _, x := range []struct {
		old, now   string
		at         int
		gone, come string
	}{
		{"", "", 0, "", ""},
		{"ab", "ab", 0, "", ""},
		{"ab", "axb", 1, "", "x"},
		{"añb", "ab", 1, "ñ", ""},
		{"aaa", "aa", 2, "a", ""},
		{"мир", "мор", 1, "и", "о"},
		{"", "да", 0, "", "да"},
	} {
		at, gone, come := textChange(x.old, x.now)
		if gone != x.gone || come != x.come || (gone+come != "" && at != x.at) {
			t.Errorf("%q to %q: %d %q %q", x.old, x.now, at, gone, come)
		}
	}
}

func TestAtspiTextPiece(t *testing.T) {
	rs := []rune("да, нет\n\nконец")
	for _, x := range []struct {
		at, unit int
		want     string
	}{
		{0, 0, "д"}, {14, 0, ""}, {99, 0, ""}, {-1, 0, "д"},
		{0, 1, "да, "}, {3, 1, "да, "}, {4, 1, "нет\n\n"}, {14, 1, "конец"},
		{0, 2, "да, нет\n"}, {7, 2, "да, нет\n"}, {8, 2, "\n"}, {14, 3, "конец"},
	} {
		a, b := textPiece(rs, x.at, x.unit)
		if got := string(rs[a:b]); got != x.want {
			t.Errorf("at %d by %d: %q, not %q", x.at, x.unit, got, x.want)
		}
	}
	for unit := range 4 {
		if a, b := textPiece(nil, 0, unit); a != 0 || b != 0 {
			t.Error("of no text", unit, a, b)
		}
	}
}

func TestAtspiNode(t *testing.T) {
	bits := func(n AccessNode) (all []int) {
		s := atspiStateOf(&n)
		for b := range 64 {
			if s>>b&1 != 0 && b != atspiVisible && b != atspiEnabled && b != atspiSensitive {
				all = append(all, b)
			}
		}
		return all
	}
	for _, x := range []struct {
		n      AccessNode
		role   uint32
		states []int
		acts   []string
	}{
		{AccessNode{Role: RoleButton, Invoke: true}, atspiPushButton, nil, []string{"click"}},
		{AccessNode{Role: RoleButton, Invoke: true, Checked: AccessYes}, atspiToggleButton,
			[]int{atspiChecked, atspiPressed, atspiCheckable}, []string{"toggle"}},
		{AccessNode{Role: RoleRadio, Invoke: true, Selected: AccessYes}, atspiRadioButton,
			[]int{atspiChecked, atspiCheckable}, []string{"click"}},
		{AccessNode{Role: RoleListItem, Invoke: true, Selected: AccessNo}, atspiListItem,
			[]int{atspiSelectable}, []string{"activate", "select"}},
		{AccessNode{Role: RoleMenuItem, Invoke: true, Expanded: AccessNo}, atspiMenu,
			[]int{atspiCollapsed, atspiExpandable}, []string{"click", "expand"}},
		{AccessNode{Role: RoleEdit, HasValue: true, Editable: true}, atspiEntry,
			[]int{atspiEditable, atspiSingleLine, atspiSelectableText}, nil},
		{AccessNode{Role: RoleEdit, HasValue: true, Password: true}, atspiPasswordText,
			[]int{atspiSingleLine, atspiSelectableText, atspiReadOnly}, nil},
		{AccessNode{Role: RoleProgress}, atspiProgressBar, []int{atspiIndeterminate}, nil},
	} {
		if r := atspiRoleOf(&x.n, false); r != x.role {
			t.Errorf("%+v: the role %d", x.n, r)
		}
		if b := bits(x.n); !reflect.DeepEqual(b, x.states) {
			t.Errorf("%+v: the states %v", x.n, b)
		}
		var acts []string
		for _, a := range atspiActions(&x.n) {
			acts = append(acts, a.name)
		}
		if !reflect.DeepEqual(acts, x.acts) {
			t.Errorf("%+v: the actions %v", x.n, acts)
		}
	}
	if atspiRoleOf(&AccessNode{Role: RoleWindow}, true) != atspiDialog {
		t.Error("a dialog")
	}
	for r, n := range atspiRoles {
		if atspiRoleNames[n] == "" {
			t.Error("no name of the role", r)
		}
	}
	n := AccessNode{Value: "мир"}
	if n.runeAt(4) != 2 || n.byteAt(2) != 4 || n.runeAt(99) != 3 || n.byteAt(99) != 6 || n.byteAt(-1) != 0 {
		t.Error("the places in a text")
	}
}
