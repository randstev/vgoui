// Package gl is OpenGL 3.3 core without cgo, for the pictures ui.GLView
// shows. A trial: it works on Windows, Linux and macOS; where the driver has
// no OpenGL 3.3, Default returns an error.
//
// The functions are named as in OpenGL without its prefix: glBindBuffer is
// g.BindBuffer. They may be called inside the function given to ui.GLView
// (or Target.Draw), nowhere else. All the views share one context: a
// program or a buffer made in one of them is seen in the others.
//
// A program that draws for others, who are not to see each other's, makes a
// context for each of them by New.
package gl

import (
	"errors"
	"fmt"
	"unsafe"
)

// ErrNotSupported is returned where there is no OpenGL 3.3
var ErrNotSupported = errors.New("gl: OpenGL 3.3 is not available")

// The constants used most; the numbers are those of OpenGL
const (
	TRIANGLES      = 0x0004
	TRIANGLE_STRIP = 0x0005
	LINES          = 0x0001
	LINE_STRIP     = 0x0003
	POINTS         = 0x0000

	DEPTH_BUFFER_BIT   = 0x0100
	STENCIL_BUFFER_BIT = 0x0400
	COLOR_BUFFER_BIT   = 0x4000

	ZERO                = 0
	ONE                 = 1
	SRC_ALPHA           = 0x0302
	ONE_MINUS_SRC_ALPHA = 0x0303
	LESS                = 0x0201
	LEQUAL              = 0x0203

	FRONT          = 0x0404
	BACK           = 0x0405
	FRONT_AND_BACK = 0x0408
	LINE           = 0x1B01
	FILL           = 0x1B02

	CULL_FACE    = 0x0B44
	DEPTH_TEST   = 0x0B71
	BLEND        = 0x0BE2
	SCISSOR_TEST = 0x0C11

	UNSIGNED_BYTE  = 0x1401
	UNSIGNED_SHORT = 0x1403
	UNSIGNED_INT   = 0x1405
	FLOAT          = 0x1406

	ARRAY_BUFFER         = 0x8892
	ELEMENT_ARRAY_BUFFER = 0x8893
	STREAM_DRAW          = 0x88E0
	STATIC_DRAW          = 0x88E4
	DYNAMIC_DRAW         = 0x88E8

	FRAGMENT_SHADER = 0x8B30
	VERTEX_SHADER   = 0x8B31

	TEXTURE_2D           = 0x0DE1
	TEXTURE0             = 0x84C0
	TEXTURE_MAG_FILTER   = 0x2800
	TEXTURE_MIN_FILTER   = 0x2801
	TEXTURE_WRAP_S       = 0x2802
	TEXTURE_WRAP_T       = 0x2803
	NEAREST              = 0x2600
	LINEAR               = 0x2601
	LINEAR_MIPMAP_LINEAR = 0x2703
	REPEAT               = 0x2901
	CLAMP_TO_EDGE        = 0x812F
	RED                  = 0x1903
	RGB                  = 0x1907
	RGBA                 = 0x1908
	R8                   = 0x8229
	RGB8                 = 0x8051
	RGBA8                = 0x8058

	VENDOR   = 0x1F00
	RENDERER = 0x1F01
	VERSION  = 0x1F02
)

const (
	compileStatus    = 0x8B81
	linkStatus       = 0x8B82
	infoLogLength    = 0x8B84
	glColor          = 0x1800
	glDepth          = 0x1801
	depthStencil     = 0x84F9
	depth24Stencil8  = 0x88F0
	readFramebuffer  = 0x8CA8
	drawFramebuffer  = 0x8CA9
	framebuffer      = 0x8D40
	renderbuffer     = 0x8D41
	colorAttachment0 = 0x8CE0
	depthStencilAtt  = 0x821A
	fbComplete       = 0x8CD5
	maxSamples       = 0x8D57
	maxRenderbuffer  = 0x84E8
	pixelPackBuffer  = 0x88EB
	packAlignment    = 0x0D05
	packRowLength    = 0x0D02
	nearestFilter    = NEAREST
)

// names are the functions of OpenGL, in the order of the constants below
var names = [...]string{
	"glActiveTexture", "glAttachShader", "glBindBuffer", "glBindFramebuffer", "glBindRenderbuffer",
	"glBindTexture", "glBindVertexArray", "glBlendFunc", "glBlitFramebuffer", "glBufferData",
	"glBufferSubData", "glCheckFramebufferStatus", "glClearBufferfv", "glClearBufferiv", "glCompileShader",
	"glCreateProgram", "glCreateShader", "glCullFace", "glDeleteBuffers", "glDeleteFramebuffers",
	"glDeleteProgram", "glDeleteRenderbuffers", "glDeleteShader", "glDeleteTextures", "glDeleteVertexArrays",
	"glDepthFunc", "glDepthMask", "glDisable", "glDrawArrays", "glDrawElements", "glDrawArraysInstanced",
	"glDrawElementsInstanced", "glEnable", "glEnableVertexAttribArray", "glFramebufferRenderbuffer",
	"glGenBuffers", "glGenFramebuffers", "glGenRenderbuffers", "glGenTextures", "glGenVertexArrays",
	"glGenerateMipmap", "glGetError", "glGetIntegerv", "glGetProgramInfoLog", "glGetProgramiv",
	"glGetShaderInfoLog", "glGetShaderiv", "glGetString", "glGetUniformLocation", "glGetAttribLocation",
	"glLinkProgram", "glPixelStorei", "glPolygonMode", "glReadPixels", "glRenderbufferStorageMultisample",
	"glScissor", "glShaderSource", "glTexImage2D", "glTexParameteri", "glTexSubImage2D", "glUniform1fv",
	"glUniform1iv", "glUniform2fv", "glUniform3fv", "glUniform4fv", "glUniformMatrix3fv", "glUniformMatrix4fv",
	"glUseProgram", "glVertexAttribDivisor", "glVertexAttribPointer", "glViewport", "glColorMask", "glFinish",
	"glBindAttribLocation", "glBindBufferBase", "glBindBufferRange", "glBindFragDataLocation", "glBindSampler",
	"glBeginQuery", "glBeginTransformFeedback", "glBlendColor", "glBlendEquationSeparate", "glBlendFuncSeparate",
	"glClearBufferuiv", "glClientWaitSync", "glCompressedTexImage2D", "glCompressedTexImage3D", "glCompressedTexSubImage2D",
	"glCompressedTexSubImage3D", "glCopyBufferSubData", "glCopyTexSubImage2D", "glCopyTexSubImage3D", "glDeleteQueries",
	"glDeleteSamplers", "glDeleteSync", "glDepthRange", "glDetachShader", "glDisableVertexAttribArray",
	"glDrawBuffers", "glEndQuery", "glEndTransformFeedback", "glFenceSync", "glFlush",
	"glFramebufferTexture2D", "glFramebufferTextureLayer", "glFrontFace", "glGenQueries", "glGenSamplers",
	"glGetActiveUniformsiv", "glGetActiveUniformBlockiv", "glGetBufferSubData", "glGetFloatv", "glGetFragDataLocation",
	"glGetInteger64v", "glGetQueryObjectuiv", "glGetStringi", "glGetSynciv", "glGetUniformBlockIndex",
	"glGetUniformIndices", "glGetUniformfv", "glGetUniformiv", "glGetUniformuiv", "glLineWidth",
	"glPolygonOffset", "glPrimitiveRestartIndex", "glReadBuffer", "glSampleCoverage", "glSamplerParameterfv",
	"glSamplerParameteri", "glStencilFuncSeparate", "glStencilMaskSeparate", "glStencilOpSeparate", "glTexImage3D",
	"glTexParameterfv", "glTexSubImage3D", "glTransformFeedbackVaryings", "glUniform1uiv", "glUniform2iv",
	"glUniform2uiv", "glUniform3iv", "glUniform3uiv", "glUniform4iv", "glUniform4uiv",
	"glUniformBlockBinding", "glUniformMatrix2fv", "glUniformMatrix2x3fv", "glUniformMatrix2x4fv", "glUniformMatrix3x2fv",
	"glUniformMatrix3x4fv", "glUniformMatrix4x2fv", "glUniformMatrix4x3fv", "glVertexAttrib4fv", "glVertexAttribI4iv",
	"glVertexAttribI4uiv", "glVertexAttribIPointer",
}

const (
	fActiveTexture = iota
	fAttachShader
	fBindBuffer
	fBindFramebuffer
	fBindRenderbuffer
	fBindTexture
	fBindVertexArray
	fBlendFunc
	fBlitFramebuffer
	fBufferData
	fBufferSubData
	fCheckFramebufferStatus
	fClearBufferfv
	fClearBufferiv
	fCompileShader
	fCreateProgram
	fCreateShader
	fCullFace
	fDeleteBuffers
	fDeleteFramebuffers
	fDeleteProgram
	fDeleteRenderbuffers
	fDeleteShader
	fDeleteTextures
	fDeleteVertexArrays
	fDepthFunc
	fDepthMask
	fDisable
	fDrawArrays
	fDrawElements
	fDrawArraysInstanced
	fDrawElementsInstanced
	fEnable
	fEnableVertexAttribArray
	fFramebufferRenderbuffer
	fGenBuffers
	fGenFramebuffers
	fGenRenderbuffers
	fGenTextures
	fGenVertexArrays
	fGenerateMipmap
	fGetError
	fGetIntegerv
	fGetProgramInfoLog
	fGetProgramiv
	fGetShaderInfoLog
	fGetShaderiv
	fGetString
	fGetUniformLocation
	fGetAttribLocation
	fLinkProgram
	fPixelStorei
	fPolygonMode
	fReadPixels
	fRenderbufferStorageMultisample
	fScissor
	fShaderSource
	fTexImage2D
	fTexParameteri
	fTexSubImage2D
	fUniform1fv
	fUniform1iv
	fUniform2fv
	fUniform3fv
	fUniform4fv
	fUniformMatrix3fv
	fUniformMatrix4fv
	fUseProgram
	fVertexAttribDivisor
	fVertexAttribPointer
	fViewport
	fColorMask
	fFinish
	fBindAttribLocation
	fBindBufferBase
	fBindBufferRange
	fBindFragDataLocation
	fBindSampler
	fBeginQuery
	fBeginTransformFeedback
	fBlendColor
	fBlendEquationSeparate
	fBlendFuncSeparate
	fClearBufferuiv
	fClientWaitSync
	fCompressedTexImage2D
	fCompressedTexImage3D
	fCompressedTexSubImage2D
	fCompressedTexSubImage3D
	fCopyBufferSubData
	fCopyTexSubImage2D
	fCopyTexSubImage3D
	fDeleteQueries
	fDeleteSamplers
	fDeleteSync
	fDepthRange
	fDetachShader
	fDisableVertexAttribArray
	fDrawBuffers
	fEndQuery
	fEndTransformFeedback
	fFenceSync
	fFlush
	fFramebufferTexture2D
	fFramebufferTextureLayer
	fFrontFace
	fGenQueries
	fGenSamplers
	fGetActiveUniformsiv
	fGetActiveUniformBlockiv
	fGetBufferSubData
	fGetFloatv
	fGetFragDataLocation
	fGetInteger64v
	fGetQueryObjectuiv
	fGetStringi
	fGetSynciv
	fGetUniformBlockIndex
	fGetUniformIndices
	fGetUniformfv
	fGetUniformiv
	fGetUniformuiv
	fLineWidth
	fPolygonOffset
	fPrimitiveRestartIndex
	fReadBuffer
	fSampleCoverage
	fSamplerParameterfv
	fSamplerParameteri
	fStencilFuncSeparate
	fStencilMaskSeparate
	fStencilOpSeparate
	fTexImage3D
	fTexParameterfv
	fTexSubImage3D
	fTransformFeedbackVaryings
	fUniform1uiv
	fUniform2iv
	fUniform2uiv
	fUniform3iv
	fUniform3uiv
	fUniform4iv
	fUniform4uiv
	fUniformBlockBinding
	fUniformMatrix2fv
	fUniformMatrix2x3fv
	fUniformMatrix2x4fv
	fUniformMatrix3x2fv
	fUniformMatrix3x4fv
	fUniformMatrix4x2fv
	fUniformMatrix4x3fv
	fVertexAttrib4fv
	fVertexAttribI4iv
	fVertexAttribI4uiv
	fVertexAttribIPointer
	fCount
)

// GL are the functions of OpenGL
type GL struct {
	procs [fCount]uintptr
	clear [4]float32
	byValue
}

func b(v bool) uintptr {
	if v {
		return 1
	}
	return 0
}

// i is a GLint as an argument
func i(v int) uintptr { return uintptr(uint32(int32(v))) }

func (g *GL) ActiveTexture(unit uint32) { call(g.procs[fActiveTexture], uintptr(unit)) }
func (g *GL) AttachShader(program, shader uint32) {
	call(g.procs[fAttachShader], uintptr(program), uintptr(shader))
}
func (g *GL) BindBuffer(target, buf uint32) {
	call(g.procs[fBindBuffer], uintptr(target), uintptr(buf))
}
func (g *GL) BindTexture(target, tex uint32) {
	call(g.procs[fBindTexture], uintptr(target), uintptr(tex))
}
func (g *GL) BindVertexArray(vao uint32) { call(g.procs[fBindVertexArray], uintptr(vao)) }
func (g *GL) BlendFunc(src, dst uint32)  { call(g.procs[fBlendFunc], uintptr(src), uintptr(dst)) }

// Bytes are the bytes of the numbers of s, for BufferData and TexImage2D
func Bytes[T any](s []T) []byte {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&s[0])), len(s)*int(unsafe.Sizeof(s[0])))
}

func ptr(s []byte) unsafe.Pointer {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Pointer(&s[0])
}

// BufferData fills the buffer bound; see Bytes
func (g *GL) BufferData(target uint32, data []byte, usage uint32) {
	call(g.procs[fBufferData], uintptr(target), uintptr(len(data)), uintptr(ptr(data)), uintptr(usage))
}

func (g *GL) BufferSubData(target uint32, offset int, data []byte) {
	call(g.procs[fBufferSubData], uintptr(target), uintptr(offset), uintptr(len(data)), uintptr(ptr(data)))
}

// ClearColor is the colour of Clear, 0..1. The parts of the picture with
// alpha below 1 let what is under the view through (the colours are to be
// multiplied by alpha then).
func (g *GL) ClearColor(red, green, blue, alpha float32) {
	g.clear = [4]float32{red, green, blue, alpha}
}

// Clear clears what is drawn to; mask is COLOR_BUFFER_BIT|DEPTH_BUFFER_BIT|...
func (g *GL) Clear(mask uint32) {
	// not glClear with its glClearColor: floats are not passed by value
	// the same way on every processor
	if mask&COLOR_BUFFER_BIT != 0 {
		call(g.procs[fClearBufferfv], glColor, 0, uintptr(unsafe.Pointer(&g.clear)))
	}
	if mask&DEPTH_BUFFER_BIT != 0 {
		one := [1]float32{1}
		call(g.procs[fClearBufferfv], glDepth, 0, uintptr(unsafe.Pointer(&one)))
	}
	if mask&STENCIL_BUFFER_BIT != 0 {
		var zero [1]int32
		call(g.procs[fClearBufferiv], 0x1802, 0, uintptr(unsafe.Pointer(&zero)))
	}
}

func (g *GL) CullFace(mode uint32)      { call(g.procs[fCullFace], uintptr(mode)) }
func (g *GL) DeleteProgram(p uint32)    { call(g.procs[fDeleteProgram], uintptr(p)) }
func (g *GL) DepthFunc(f uint32)        { call(g.procs[fDepthFunc], uintptr(f)) }
func (g *GL) DepthMask(on bool)         { call(g.procs[fDepthMask], b(on)) }
func (g *GL) Disable(what uint32)       { call(g.procs[fDisable], uintptr(what)) }
func (g *GL) Enable(what uint32)        { call(g.procs[fEnable], uintptr(what)) }
func (g *GL) GenerateMipmap(tgt uint32) { call(g.procs[fGenerateMipmap], uintptr(tgt)) }
func (g *GL) UseProgram(p uint32)       { call(g.procs[fUseProgram], uintptr(p)) }

func (g *GL) ColorMask(red, green, blue, alpha bool) {
	call(g.procs[fColorMask], b(red), b(green), b(blue), b(alpha))
}

func (g *GL) PolygonMode(face, mode uint32) {
	call(g.procs[fPolygonMode], uintptr(face), uintptr(mode))
}

func (g *GL) DrawArrays(mode uint32, first, count int) {
	call(g.procs[fDrawArrays], uintptr(mode), i(first), i(count))
}

func (g *GL) DrawArraysInstanced(mode uint32, first, count, instances int) {
	call(g.procs[fDrawArraysInstanced], uintptr(mode), i(first), i(count), i(instances))
}

// DrawElements: offset is in bytes, in the ELEMENT_ARRAY_BUFFER
func (g *GL) DrawElements(mode uint32, count int, typ uint32, offset int) {
	call(g.procs[fDrawElements], uintptr(mode), i(count), uintptr(typ), uintptr(offset))
}

func (g *GL) DrawElementsInstanced(mode uint32, count int, typ uint32, offset, instances int) {
	call(g.procs[fDrawElementsInstanced], uintptr(mode), i(count), uintptr(typ), uintptr(offset), i(instances))
}

func (g *GL) gen(f int) uint32 {
	var n [1]uint32
	call(g.procs[f], 1, uintptr(unsafe.Pointer(&n)))
	return n[0]
}

func (g *GL) del(f int, name uint32) {
	n := [1]uint32{name}
	call(g.procs[f], 1, uintptr(unsafe.Pointer(&n)))
}

func (g *GL) GenBuffer() uint32              { return g.gen(fGenBuffers) }
func (g *GL) GenTexture() uint32             { return g.gen(fGenTextures) }
func (g *GL) GenVertexArray() uint32         { return g.gen(fGenVertexArrays) }
func (g *GL) DeleteBuffer(n uint32)          { g.del(fDeleteBuffers, n) }
func (g *GL) DeleteTexture(n uint32)         { g.del(fDeleteTextures, n) }
func (g *GL) DeleteVertexArray(n uint32)     { g.del(fDeleteVertexArrays, n) }
func (g *GL) GetError() uint32               { return uint32(call(g.procs[fGetError])) }
func (g *GL) EnableVertexAttribArray(n int)  { call(g.procs[fEnableVertexAttribArray], i(n)) }
func (g *GL) VertexAttribDivisor(n, div int) { call(g.procs[fVertexAttribDivisor], i(n), i(div)) }

// VertexAttribPointer: stride and offset are in bytes
func (g *GL) VertexAttribPointer(n, size int, typ uint32, normalized bool, stride, offset int) {
	call(g.procs[fVertexAttribPointer], i(n), i(size), uintptr(typ), b(normalized), i(stride), uintptr(offset))
}

// GetString is VENDOR, RENDERER or VERSION
func (g *GL) GetString(name uint32) string { return goString(call(g.procs[fGetString], uintptr(name))) }

func (g *GL) getInt(name uint32) int {
	var n [4]int32
	call(g.procs[fGetIntegerv], uintptr(name), uintptr(unsafe.Pointer(&n)))
	return int(n[0])
}

func (g *GL) location(f int, program uint32, name string) int {
	s := append([]byte(name), 0)
	return int(int32(call(g.procs[f], uintptr(program), uintptr(unsafe.Pointer(&s[0])))))
}

// GetUniformLocation is -1 for a name the program has not (or does not use)
func (g *GL) GetUniformLocation(program uint32, name string) int {
	return g.location(fGetUniformLocation, program, name)
}

func (g *GL) GetAttribLocation(program uint32, name string) int {
	return g.location(fGetAttribLocation, program, name)
}

func (g *GL) Scissor(x, y, w, h int)  { call(g.procs[fScissor], i(x), i(y), i(w), i(h)) }
func (g *GL) Viewport(x, y, w, h int) { call(g.procs[fViewport], i(x), i(y), i(w), i(h)) }

func (g *GL) TexParameteri(target, name uint32, v int) {
	call(g.procs[fTexParameteri], uintptr(target), uintptr(name), i(v))
}

// TexImage2D gives the texture bound its picture; nil: an empty one
func (g *GL) TexImage2D(target uint32, level, internal, w, h int, format, typ uint32, pix []byte) {
	call(g.procs[fTexImage2D], uintptr(target), i(level), i(internal), i(w), i(h), 0, uintptr(format), uintptr(typ), uintptr(ptr(pix)))
}

func (g *GL) TexSubImage2D(target uint32, level, x, y, w, h int, format, typ uint32, pix []byte) {
	call(g.procs[fTexSubImage2D], uintptr(target), i(level), i(x), i(y), i(w), i(h), uintptr(format), uintptr(typ), uintptr(ptr(pix)))
}

func (g *GL) Uniform1i(loc, v int) {
	n := [1]int32{int32(v)}
	call(g.procs[fUniform1iv], i(loc), 1, uintptr(unsafe.Pointer(&n)))
}

func (g *GL) Uniform1f(loc int, x float32) {
	v := [1]float32{x}
	call(g.procs[fUniform1fv], i(loc), 1, uintptr(unsafe.Pointer(&v)))
}

func (g *GL) Uniform2f(loc int, x, y float32) {
	v := [2]float32{x, y}
	call(g.procs[fUniform2fv], i(loc), 1, uintptr(unsafe.Pointer(&v)))
}

func (g *GL) Uniform3f(loc int, x, y, z float32) {
	v := [3]float32{x, y, z}
	call(g.procs[fUniform3fv], i(loc), 1, uintptr(unsafe.Pointer(&v)))
}

func (g *GL) Uniform4f(loc int, x, y, z, w float32) {
	v := [4]float32{x, y, z, w}
	call(g.procs[fUniform4fv], i(loc), 1, uintptr(unsafe.Pointer(&v)))
}

// UniformMatrix3 sets a mat3; the columns of m one after another
func (g *GL) UniformMatrix3(loc int, m *[9]float32) {
	call(g.procs[fUniformMatrix3fv], i(loc), 1, 0, uintptr(unsafe.Pointer(m)))
}

// UniformMatrix4 sets a mat4; the columns of m one after another
func (g *GL) UniformMatrix4(loc int, m *[16]float32) {
	call(g.procs[fUniformMatrix4fv], i(loc), 1, 0, uintptr(unsafe.Pointer(m)))
}

// Program makes a program of the sources of its vertex and fragment
// shaders; the error has what the driver tells
func (g *GL) Program(vertex, fragment string) (uint32, error) {
	p := uint32(call(g.procs[fCreateProgram]))
	for k, src := range []string{vertex, fragment} {
		kind := [2]uint32{VERTEX_SHADER, FRAGMENT_SHADER}[k]
		s := uint32(call(g.procs[fCreateShader], uintptr(kind)))
		g.shaderSource(s, src)
		call(g.procs[fCompileShader], uintptr(s))
		if err := g.status(s, fGetShaderiv, fGetShaderInfoLog, compileStatus); err != nil {
			call(g.procs[fDeleteShader], uintptr(s))
			g.DeleteProgram(p)
			return 0, fmt.Errorf("gl: the %s shader: %w", [2]string{"vertex", "fragment"}[k], err)
		}
		g.AttachShader(p, s)
		call(g.procs[fDeleteShader], uintptr(s)) // it lives as long as the program
	}
	call(g.procs[fLinkProgram], uintptr(p))
	if err := g.status(p, fGetProgramiv, fGetProgramInfoLog, linkStatus); err != nil {
		g.DeleteProgram(p)
		return 0, fmt.Errorf("gl: the program: %w", err)
	}
	return p, nil
}

func (g *GL) status(name uint32, get, log int, what uintptr) error {
	var n [1]int32
	call(g.procs[get], uintptr(name), what, uintptr(unsafe.Pointer(&n)))
	if n[0] != 0 {
		return nil
	}
	call(g.procs[get], uintptr(name), infoLogLength, uintptr(unsafe.Pointer(&n)))
	buf := make([]byte, max(int(n[0]), 1)+1)
	call(g.procs[log], uintptr(name), uintptr(len(buf)), 0, uintptr(unsafe.Pointer(&buf[0])))
	return errors.New(cString(buf))
}

func cString(s []byte) string {
	for k, ch := range s {
		if ch == 0 {
			return string(s[:k])
		}
	}
	return string(s)
}

func goString(p uintptr) string {
	if p == 0 {
		return ""
	}
	at := *(*unsafe.Pointer)(unsafe.Pointer(&p)) // memory of the driver
	var s []byte
	for k := 0; ; k++ {
		ch := *(*byte)(unsafe.Add(at, k))
		if ch == 0 {
			return string(s)
		}
		s = append(s, ch)
	}
}

func (g *GL) shaderSource(shader uint32, src string) {
	text := append([]byte(src), 0)
	lines := [1]*byte{&text[0]}
	call(g.procs[fShaderSource], uintptr(shader), 1, uintptr(unsafe.Pointer(&lines)), 0)
}
