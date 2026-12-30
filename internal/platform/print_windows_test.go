package platform

import (
	"testing"
	"unsafe"
)

// The structure is of the size the system expects, on 64 and 32 bits (on
// 32 bits it is packed): PrintDlgW gives the default printer without a
// dialog, or tells there is none, but no error of the size
func TestPrintDlgSize(t *testing.T) {
	const returnDefault = 0x400
	pd := printDlgW{flags: returnDefault}
	ok := printDlg(&pd)
	defer func() {
		for _, h := range []uintptr{pd.hDevMode, pd.hDevNames} {
			if h != 0 {
				procGlobalFree.Call(h)
			}
		}
	}()
	code, _, _ := procCommDlgExtendedError.Call()
	t.Logf("%d bits: ok %v, error 0x%x", 8*unsafe.Sizeof(uintptr(0)), ok, code)
	const cderrStructSize = 1
	if code == cderrStructSize {
		t.Fatal("PrintDlgW: the size of the structure is wrong")
	}
	if ok && pd.hDevNames == 0 {
		t.Error("no printer came back")
	}
}
