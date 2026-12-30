// Package scene is a view in three dimensions drawn by OpenGL: the left
// button turns it, the wheel brings it closer
package scene

import (
	"fmt"
	"image/color"
	"math"
	"time"

	"github.com/randstev/vgoui/gl"
	"github.com/randstev/vgoui/ui"
)

type app struct {
	spin, wire bool
	detail     float64 // rings of the knot
	turn, tilt float64
	dist       float64
	last       time.Time

	// in the memory of the video card, made by the first picture
	program, vao, vbo, ebo uint32
	made                   int // the detail of the mesh there
	count                  int
	err                    error

	// how long the pictures take
	frames  int
	since   time.Time
	fps     float64
	drawn   time.Duration // sum of the pictures, with the copying
	picture time.Duration
}

// New makes the data of one window and returns its view
func New() func(u *ui.Ctx) {
	a := &app{spin: true, detail: 200, tilt: 0.4, dist: 7}
	return a.view
}

// look is what the picture depends on: it is drawn again when it changes
type look struct {
	turn, tilt, dist, detail float64
	wire, dark               bool
}

func (a *app) view(u *ui.Ctx) {
	if a.spin {
		now := u.Animate()
		if !a.last.IsZero() {
			a.turn += min(now.Sub(a.last).Seconds(), 0.1) * 0.8
		}
		a.last = now
	} else {
		a.last = time.Time{}
	}
	u.Row(func() {
		u.Checkbox("Spin", &a.spin)
		u.Checkbox("Wires", &a.wire)
		u.Label("Detail:")
		u.Size(160, 0).Slider("detail", &a.detail, 20, 600, 10)
		u.Spacer()
		u.Color(u.Theme().DimText).Labelf("%d triangles", a.count/3)
	})
	k := look{a.turn, a.tilt, a.dist, a.detail, a.wire, u.Theme().Dark}
	start := time.Now()
	ran := false
	p, in, err := u.GLView("scene", k, func(g *gl.GL, w, h int) {
		ran = true
		a.draw(g, w, h, k)
	})
	if ran {
		a.note(time.Since(start))
	}
	if err == nil {
		err = a.err
	}
	if in.Down && (in.DX != 0 || in.DY != 0) {
		a.turn += in.DX * 0.01
		a.tilt = max(-1.5, min(a.tilt+in.DY*0.01, 1.5))
		u.Changed()
	}
	if in.WheelFine != 0 {
		a.dist = max(3.5, min(a.dist*math.Pow(0.9, in.WheelFine), 30))
		u.Changed()
	}
	u.ContextMenu("menu", func() {
		u.MenuCheck("&Spin", "", &a.spin)
		u.MenuCheck("&Wires", "", &a.wire)
		if u.MenuItem("&From the front", "") {
			a.turn, a.tilt, a.dist = 0, 0, 7
		}
	})
	w, h := p.Size()
	if err != nil {
		p.Rect(0, 0, w, h, 4, u.Theme().Field)
		p.TextIn(0, 0, w, h, err.Error(), u.Theme().DimText, ui.AlignCenter)
		return
	}
	// what the library draws lies over the picture
	p.Rect(10, 10, 250, 42, 6, color.NRGBA{0, 0, 0, 130})
	white := color.NRGBA{255, 255, 255, 255}
	text := "standing still"
	if a.spin && a.fps > 0 {
		text = fmt.Sprintf("%.0f frames a second", a.fps)
	} else if a.spin {
		text = "counting the frames"
	}
	p.Text(18, 14, text, white)
	p.Text(18, 32, fmt.Sprintf("OpenGL %.1f ms, window %.1f ms", ms(a.picture), ms(u.Stats().Paint)), white)
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func (a *app) note(d time.Duration) {
	if a.since.IsZero() { // the first picture: the count starts here
		a.since = time.Now()
		return
	}
	a.frames++
	a.drawn += d
	if t := time.Since(a.since); t > time.Second/2 {
		a.fps = float64(a.frames) / t.Seconds()
		a.picture = a.drawn / time.Duration(a.frames)
		a.frames, a.drawn, a.since = 0, 0, time.Now()
	}
}

const vertexShader = `#version 330 core
layout(location = 0) in vec3 pos;
layout(location = 1) in vec3 normal;
uniform mat4 view, proj;
out vec3 n, at;
void main() {
	vec4 p = view * vec4(pos, 1);
	at = p.xyz;
	n = mat3(view) * normal;
	gl_Position = proj * p;
}`

const fragmentShader = `#version 330 core
in vec3 n, at;
out vec4 color;
void main() {
	vec3 m = normalize(n), eye = normalize(-at), light = normalize(vec3(0.5, 0.8, 0.9));
	float diffuse = max(dot(m, light), 0);
	float shine = pow(max(dot(m, normalize(light + eye)), 0), 60);
	color = vec4(vec3(0.18, 0.44, 0.90) * (0.2 + 0.8 * diffuse) + vec3(0.7 * shine), 1);
}`

func (a *app) draw(g *gl.GL, w, h int, k look) {
	if a.err != nil {
		return
	}
	if a.program == 0 {
		if a.program, a.err = g.Program(vertexShader, fragmentShader); a.err != nil {
			return
		}
		a.vao, a.vbo, a.ebo = g.GenVertexArray(), g.GenBuffer(), g.GenBuffer()
	}
	g.BindVertexArray(a.vao)
	if d := int(k.detail); d != a.made {
		vertices, indices := knot(d, max(d/6, 6))
		g.BindBuffer(gl.ARRAY_BUFFER, a.vbo)
		g.BufferData(gl.ARRAY_BUFFER, gl.Bytes(vertices), gl.STATIC_DRAW)
		g.BindBuffer(gl.ELEMENT_ARRAY_BUFFER, a.ebo)
		g.BufferData(gl.ELEMENT_ARRAY_BUFFER, gl.Bytes(indices), gl.STATIC_DRAW)
		g.EnableVertexAttribArray(0)
		g.VertexAttribPointer(0, 3, gl.FLOAT, false, 24, 0)
		g.EnableVertexAttribArray(1)
		g.VertexAttribPointer(1, 3, gl.FLOAT, false, 24, 12)
		a.made, a.count = d, len(indices)
	}
	if k.dark {
		g.ClearColor(0.09, 0.10, 0.12, 1)
	} else {
		g.ClearColor(0.90, 0.92, 0.95, 1)
	}
	g.Clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)
	g.Enable(gl.DEPTH_TEST)
	mode := uint32(gl.FILL)
	if k.wire {
		mode = gl.LINE
	}
	g.PolygonMode(gl.FRONT_AND_BACK, mode)
	g.UseProgram(a.program)
	view := view(k)
	proj := perspective(0.8, float64(w)/float64(h), 0.1, 100)
	g.UniformMatrix4(g.GetUniformLocation(a.program, "view"), &view)
	g.UniformMatrix4(g.GetUniformLocation(a.program, "proj"), &proj)
	g.DrawElements(gl.TRIANGLES, a.count, gl.UNSIGNED_INT, 0)
	g.PolygonMode(gl.FRONT_AND_BACK, gl.FILL)
}

// view turns the scene about y, then tilts it about x and moves it away
func view(k look) [16]float32 {
	s, c := math.Sincos(k.turn)
	t, d := math.Sincos(k.tilt)
	m := [16]float64{
		c, t * s, -d * s, 0,
		0, d, t, 0,
		s, -t * c, d * c, 0,
		0, 0, -k.dist, 1,
	}
	return to32(m)
}

func perspective(angle, aspect, near, far float64) [16]float32 {
	f := 1 / math.Tan(angle/2)
	return to32([16]float64{
		f / aspect, 0, 0, 0,
		0, f, 0, 0,
		0, 0, (far + near) / (near - far), -1,
		0, 0, 2 * far * near / (near - far), 0,
	})
}

func to32(m [16]float64) (r [16]float32) {
	for i, v := range m {
		r[i] = float32(v)
	}
	return r
}

type vec [3]float64

func (a vec) add(b vec, k float64) vec { return vec{a[0] + b[0]*k, a[1] + b[1]*k, a[2] + b[2]*k} }

func (a vec) cross(b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func (a vec) unit() vec {
	return vec{}.add(a, 1/math.Sqrt(a[0]*a[0]+a[1]*a[1]+a[2]*a[2]))
}

// knot is a tube along a knot: the places and normals of its vertices, and
// the triangles
func knot(rings, sides int) (vertices []float32, indices []uint32) {
	curve := func(t float64) vec {
		r := 1.4 + 0.6*math.Cos(3*t)
		return vec{r * math.Cos(2*t), r * math.Sin(2*t), 0.8 * math.Sin(3*t)}
	}
	for i := range rings {
		t := 2 * math.Pi * float64(i) / float64(rings)
		at := curve(t)
		along := curve(t+1e-3).add(at, -1).unit()
		side := along.cross(vec{at[0], at[1], at[2] + 0.3}).unit()
		up := along.cross(side)
		for j := range sides {
			sin, cos := math.Sincos(2 * math.Pi * float64(j) / float64(sides))
			n := vec{}.add(side, cos).add(up, sin)
			p := at.add(n, 0.36)
			for _, v := range []vec{p, n} {
				vertices = append(vertices, float32(v[0]), float32(v[1]), float32(v[2]))
			}
			id := func(i, j int) uint32 { return uint32(i%rings*sides + j%sides) }
			a, b, c, d := id(i, j), id(i+1, j), id(i+1, j+1), id(i, j+1)
			indices = append(indices, a, b, c, a, c, d)
		}
	}
	return vertices, indices
}
