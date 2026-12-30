package gl

import (
	"fmt"
	"image"
	"image/color"
	"runtime"
	"testing"
)

func context(t testing.TB) *Context {
	if len(names) != fCount {
		t.Fatal("the names and the constants differ", len(names), fCount)
	}
	c, err := Default()
	if err != nil {
		t.Skip(err)
	}
	return c
}

const vertex = `#version 330 core
layout(location = 0) in vec2 pos;
void main() { gl_Position = vec4(pos, 0, 1); }`

const fragment = `#version 330 core
uniform vec4 col;
out vec4 c;
void main() { c = col; }`

// A triangle over the upper left half: the image is the right way up
func TestDraw(t *testing.T) {
	c := context(t)
	img := image.NewRGBA(image.Rect(0, 0, 61, 40))
	target := c.NewTarget()
	var bad uint32
	err := target.Draw(img, func(g *GL, w, h int) {
		p, err := g.Program(vertex, fragment)
		if err != nil {
			t.Error(err)
			return
		}
		vao, buf := g.GenVertexArray(), g.GenBuffer()
		g.BindVertexArray(vao)
		g.BindBuffer(ARRAY_BUFFER, buf)
		g.BufferData(ARRAY_BUFFER, Bytes([]float32{-1, 1, -1, -1, 1, 1}), STATIC_DRAW)
		g.EnableVertexAttribArray(0)
		g.VertexAttribPointer(0, 2, FLOAT, false, 8, 0)
		g.ClearColor(0, 0, 1, 1)
		g.Clear(COLOR_BUFFER_BIT | DEPTH_BUFFER_BIT | STENCIL_BUFFER_BIT)
		g.UseProgram(p)
		g.Uniform4f(g.GetUniformLocation(p, "col"), 1, 0, 0, 1)
		g.DrawArrays(TRIANGLES, 0, 3)
		bad = g.GetError()
	})
	if err != nil || bad != 0 {
		t.Fatal(err, bad)
	}
	for _, x := range []struct {
		x, y int
		col  color.RGBA
	}{{2, 2, color.RGBA{255, 0, 0, 255}}, {58, 37, color.RGBA{0, 0, 255, 255}}, {2, 30, color.RGBA{255, 0, 0, 255}}} {
		if got := img.RGBAAt(x.x, x.y); got != x.col {
			t.Errorf("at %d,%d: %v, want %v", x.x, x.y, got, x.col)
		}
	}
	c.Do(func(g *GL) { t.Log(g.GetString(VERSION), g.GetString(RENDERER)) })
}

func TestProgramError(t *testing.T) {
	c := context(t)
	c.Do(func(g *GL) {
		if _, err := g.Program(vertex, "#version 330 core\nnonsense"); err == nil {
			t.Error("no error")
		}
	})
}

// Targets no longer used leave the context
func TestCleanup(t *testing.T) {
	c := context(t)
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for range 20 {
		if err := c.NewTarget().Draw(img, func(g *GL, w, h int) {}); err != nil {
			t.Fatal(err)
		}
	}
	runtime.GC()
	runtime.GC()
	for range 100 {
		runtime.Gosched()
	}
	if err := c.Do(func(g *GL) {
		if e := g.GetError(); e != 0 {
			t.Error(e)
		}
	}); err != nil {
		t.Fatal(err)
	}
}

// An empty scene: the price of the copying
func BenchmarkDraw(b *testing.B) {
	c := context(b)
	for _, s := range []image.Point{{800, 600}, {1920, 1080}, {3840, 2160}} {
		b.Run(fmt.Sprintf("%dx%d", s.X, s.Y), func(b *testing.B) {
			img := image.NewRGBA(image.Rectangle{Max: s})
			target := c.NewTarget()
			for b.Loop() {
				target.Draw(img, func(g *GL, w, h int) { g.Clear(COLOR_BUFFER_BIT | DEPTH_BUFFER_BIT) })
			}
		})
	}
}

// Contexts made by New share nothing, and what a function writes through a
// slice arrives
func TestNew(t *testing.T) {
	context(t)
	var list []*Context
	for k := range 3 {
		c, err := New()
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, c)
		if err := c.Bind(); err != nil {
			t.Fatal(err)
		}
		g := &c.GL
		buf := g.GenBuffer()
		g.BindBuffer(ARRAY_BUFFER, buf)
		g.BufferData(ARRAY_BUFFER, []byte{byte(k), 2, 3, 4}, STATIC_DRAW)
		g.BlendColor(0.25, 0.5, float32(k)/4, 1)
		g.DepthRange(0.25, 0.5)
		c.Release()
	}
	for k, c := range list {
		if err := c.Bind(); err != nil {
			t.Fatal(err)
		}
		g := &c.GL
		got := make([]byte, 4)
		g.GetBufferSubData(ARRAY_BUFFER, 0, got)
		color, depth := make([]float32, 4), make([]float32, 2)
		g.GetFloatv(0x8005, color) // BLEND_COLOR
		g.GetFloatv(0x0B70, depth) // DEPTH_RANGE
		if got[0] != byte(k) || got[3] != 4 || color[0] != 0.25 || color[2] != float32(k)/4 || depth[0] != 0.25 || depth[1] != 0.5 || g.GetError() != 0 {
			t.Error(k, got, color, depth)
		}
		if k == 0 && len(g.Extensions()) == 0 {
			t.Error("no extensions")
		}
		c.Release()
		c.Close()
		if c.Bind() == nil {
			t.Error("a closed context is bound")
		}
	}
}

// The functions with more than eight arguments, which Apple passes in
// another way
func TestManyArguments(t *testing.T) {
	c := context(t)
	c.Do(func(g *GL) {
		const texture3D = 0x806F
		tex := g.GenTexture()
		g.BindTexture(texture3D, tex)
		g.TexImage3D(texture3D, 0, RGBA8, 2, 2, 2, RGBA, UNSIGNED_BYTE, make([]byte, 32))
		g.TexSubImage3D(texture3D, 0, 1, 1, 1, 1, 1, 1, RGBA, UNSIGNED_BYTE, []byte{1, 2, 3, 4})
		fb := g.GenFramebuffer()
		g.BindFramebuffer(framebuffer, fb)
		g.FramebufferTextureLayer(framebuffer, colorAttachment0, tex, 0, 1)
		got := make([]byte, 16)
		g.PixelStorei(packRowLength, 0) // (Target.Draw leaves its own)
		g.ReadPixels(0, 0, 2, 2, RGBA, UNSIGNED_BYTE, got, 0)
		if e := g.GetError(); e != 0 || got[12] != 1 || got[15] != 4 || got[0] != 0 {
			t.Error(e, got)
		}
		g.BindFramebuffer(framebuffer, 0)
		g.DeleteFramebuffer(fb)
		g.DeleteTexture(tex)
	})
}
