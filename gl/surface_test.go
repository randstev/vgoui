package gl

import "testing"

func TestSurface(t *testing.T) {
	c, err := New()
	if err != nil {
		t.Skip(err)
	}
	defer c.Close()
	if err := c.Bind(); err != nil {
		t.Fatal(err)
	}
	defer c.Release()
	g := &c.GL
	s, err := g.NewSurface(30, 20)
	if err != nil {
		t.Skip(err)
	}
	fb := g.GenFramebuffer()
	g.BindFramebuffer(0x8D40, fb)
	g.FramebufferTexture2D(0x8D40, 0x8CE0, TEXTURE_RECTANGLE, s.Texture, 0)
	if x := g.CheckFramebufferStatus(0x8D40); x != 0x8CD5 {
		t.Fatalf("the framebuffer is not complete: %#x", x)
	}
	g.ClearBufferfv(0x1800, 0, []float32{1, 0.2, 0, 1})
	g.Enable(0x0C11) // the row 0 in another color
	g.Scissor(0, 0, 30, 1)
	g.ClearBufferfv(0x1800, 0, []float32{0, 0, 1, 1})
	g.Flush()
	err = s.Read(func(pix []byte, stride int) {
		if at := [4]byte(pix); at != [4]byte{255, 0, 0, 255} {
			t.Errorf("the row 0 is %v", at)
		}
		if at := [4]byte(pix[19*stride+29*4:]); at != [4]byte{0, 51, 255, 255} {
			t.Errorf("the last pixel is %v", at)
		}
	})
	if err != nil || s.Ref() == 0 {
		t.Error(err, s.Ref())
	}
	if e := g.GetError(); e != 0 {
		t.Errorf("error %#x", e)
	}
	g.DeleteTexture(s.Texture)
	g.DeleteFramebuffer(fb)
}
