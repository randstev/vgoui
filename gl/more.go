package gl

import (
	"runtime"
	"unsafe"
)

// The rest of the functions of OpenGL 3.3, those that a program with shaders
// of its own seldom needs: pictures to draw into, samplers, blocks of
// uniforms, queries. Where OpenGL takes a pointer they take a slice, and
// nothing checks that it is as long as OpenGL reads or writes.

// at is where a slice is. It is made a uintptr in the call itself, which
// keeps the memory in its place only then.
func at[T any](s []T) unsafe.Pointer {
	if len(s) == 0 {
		return nil
	}
	return unsafe.Pointer(&s[0])
}

func (g *GL) CreateShader(kind uint32) uint32 {
	return uint32(call(g.procs[fCreateShader], uintptr(kind)))
}
func (g *GL) DeleteShader(s uint32) { call(g.procs[fDeleteShader], uintptr(s)) }
func (g *GL) CreateProgram() uint32 { return uint32(call(g.procs[fCreateProgram])) }
func (g *GL) LinkProgram(p uint32)  { call(g.procs[fLinkProgram], uintptr(p)) }
func (g *GL) DetachShader(program, shader uint32) {
	call(g.procs[fDetachShader], uintptr(program), uintptr(shader))
}

// CompileShader compiles a source; the error has what the driver tells
func (g *GL) CompileShader(shader uint32, source string) error {
	g.shaderSource(shader, source)
	call(g.procs[fCompileShader], uintptr(shader))
	return g.status(shader, fGetShaderiv, fGetShaderInfoLog, compileStatus)
}

// ProgramStatus is the error of LinkProgram, nil if the program was linked
func (g *GL) ProgramStatus(p uint32) error {
	return g.status(p, fGetProgramiv, fGetProgramInfoLog, linkStatus)
}

func (g *GL) BindAttribLocation(program uint32, index int, name string) {
	s := append([]byte(name), 0)
	call(g.procs[fBindAttribLocation], uintptr(program), i(index), uintptr(unsafe.Pointer(&s[0])))
}

func (g *GL) BindFragDataLocation(program uint32, index int, name string) {
	s := append([]byte(name), 0)
	call(g.procs[fBindFragDataLocation], uintptr(program), i(index), uintptr(unsafe.Pointer(&s[0])))
}

func (g *GL) GetFragDataLocation(program uint32, name string) int {
	return g.location(fGetFragDataLocation, program, name)
}

func (g *GL) GetUniformBlockIndex(program uint32, name string) uint32 {
	return uint32(g.location(fGetUniformBlockIndex, program, name))
}

func (g *GL) UniformBlockBinding(program, block, binding uint32) {
	call(g.procs[fUniformBlockBinding], uintptr(program), uintptr(block), uintptr(binding))
}

func (g *GL) GetActiveUniformBlockiv(program, block, name uint32, v []int32) {
	call(g.procs[fGetActiveUniformBlockiv], uintptr(program), uintptr(block), uintptr(name), uintptr(at(v)))
}

// GetUniformIndex is the index of a uniform for GetActiveUniformsiv,
// 0xFFFFFFFF for a name the program has not
func (g *GL) GetUniformIndex(program uint32, name string) uint32 {
	s := append([]byte(name), 0)
	names := [1]*byte{&s[0]}
	var n [1]uint32
	call(g.procs[fGetUniformIndices], uintptr(program), 1, uintptr(unsafe.Pointer(&names)), uintptr(unsafe.Pointer(&n)))
	return n[0]
}

// GetActiveUniformi is a parameter of the uniform of an index
func (g *GL) GetActiveUniformi(program, index, name uint32) int {
	in := [1]uint32{index}
	var n [1]int32
	call(g.procs[fGetActiveUniformsiv], uintptr(program), 1, uintptr(unsafe.Pointer(&in)), uintptr(name), uintptr(unsafe.Pointer(&n)))
	return int(n[0])
}

func (g *GL) GenFramebuffer() uint32         { return g.gen(fGenFramebuffers) }
func (g *GL) GenRenderbuffer() uint32        { return g.gen(fGenRenderbuffers) }
func (g *GL) GenSampler() uint32             { return g.gen(fGenSamplers) }
func (g *GL) GenQuery() uint32               { return g.gen(fGenQueries) }
func (g *GL) DeleteFramebuffer(n uint32)     { g.del(fDeleteFramebuffers, n) }
func (g *GL) DeleteRenderbuffer(n uint32)    { g.del(fDeleteRenderbuffers, n) }
func (g *GL) DeleteSampler(n uint32)         { g.del(fDeleteSamplers, n) }
func (g *GL) DeleteQuery(n uint32)           { g.del(fDeleteQueries, n) }
func (g *GL) BeginQuery(target, q uint32)    { call(g.procs[fBeginQuery], uintptr(target), uintptr(q)) }
func (g *GL) EndQuery(target uint32)         { call(g.procs[fEndQuery], uintptr(target)) }
func (g *GL) BindSampler(unit int, s uint32) { call(g.procs[fBindSampler], i(unit), uintptr(s)) }

func (g *GL) GetQueryObject(q, name uint32) uint32 {
	var n [1]uint32
	call(g.procs[fGetQueryObjectuiv], uintptr(q), uintptr(name), uintptr(unsafe.Pointer(&n)))
	return n[0]
}

func (g *GL) SamplerParameteri(s, name uint32, v int) {
	call(g.procs[fSamplerParameteri], uintptr(s), uintptr(name), i(v))
}

func (g *GL) SamplerParameterf(s, name uint32, v float32) {
	n := [1]float32{v}
	call(g.procs[fSamplerParameterfv], uintptr(s), uintptr(name), uintptr(unsafe.Pointer(&n)))
}

func (g *GL) TexParameterf(target, name uint32, v float32) {
	n := [1]float32{v}
	call(g.procs[fTexParameterfv], uintptr(target), uintptr(name), uintptr(unsafe.Pointer(&n)))
}

func (g *GL) BindFramebuffer(target, fb uint32) {
	call(g.procs[fBindFramebuffer], uintptr(target), uintptr(fb))
}

func (g *GL) BindRenderbuffer(rb uint32) { call(g.procs[fBindRenderbuffer], renderbuffer, uintptr(rb)) }

// RenderbufferStorage: samples is 0 for a picture without antialiasing
func (g *GL) RenderbufferStorage(samples int, format uint32, w, h int) {
	call(g.procs[fRenderbufferStorageMultisample], renderbuffer, i(samples), uintptr(format), i(w), i(h))
}

func (g *GL) FramebufferRenderbuffer(target, attachment, rb uint32) {
	call(g.procs[fFramebufferRenderbuffer], uintptr(target), uintptr(attachment), renderbuffer, uintptr(rb))
}

func (g *GL) FramebufferTexture2D(target, attachment, textarget, tex uint32, level int) {
	call(g.procs[fFramebufferTexture2D], uintptr(target), uintptr(attachment), uintptr(textarget), uintptr(tex), i(level))
}

func (g *GL) FramebufferTextureLayer(target, attachment, tex uint32, level, layer int) {
	call(g.procs[fFramebufferTextureLayer], uintptr(target), uintptr(attachment), uintptr(tex), i(level), i(layer))
}

func (g *GL) CheckFramebufferStatus(target uint32) uint32 {
	return uint32(call(g.procs[fCheckFramebufferStatus], uintptr(target)))
}

func (g *GL) BlitFramebuffer(x0, y0, x1, y1, u0, v0, u1, v1 int, mask, filter uint32) {
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		// (see Target.Draw)
		call(g.procs[fBlitFramebuffer], i(x0), i(y0), i(x1), i(y1), i(u0), i(v0), i(u1), i(v1), uintptr(mask)|uintptr(filter)<<32)
		return
	}
	call(g.procs[fBlitFramebuffer], i(x0), i(y0), i(x1), i(y1), i(u0), i(v0), i(u1), i(v1), uintptr(mask), uintptr(filter))
}

func (g *GL) DrawBuffers(list []uint32) {
	call(g.procs[fDrawBuffers], uintptr(len(list)), uintptr(at(list)))
}
func (g *GL) ReadBuffer(b uint32) { call(g.procs[fReadBuffer], uintptr(b)) }

// ClearBufferfv clears one of what is drawn to: buffer is COLOR, DEPTH or
// STENCIL of glClearBuffer (0x1800 to 0x1802)
func (g *GL) ClearBufferfv(buffer uint32, n int, v []float32) {
	call(g.procs[fClearBufferfv], uintptr(buffer), i(n), uintptr(at(v)))
}

func (g *GL) ClearBufferiv(buffer uint32, n int, v []int32) {
	call(g.procs[fClearBufferiv], uintptr(buffer), i(n), uintptr(at(v)))
}

func (g *GL) ClearBufferuiv(buffer uint32, n int, v []uint32) {
	call(g.procs[fClearBufferuiv], uintptr(buffer), i(n), uintptr(at(v)))
}

// ReadPixels writes the pixels into pix, or into the PIXEL_PACK_BUFFER at an
// offset if pix is nil
func (g *GL) ReadPixels(x, y, w, h int, format, typ uint32, pix []byte, offset int) {
	p := uintptr(offset)
	if pix != nil {
		call(g.procs[fReadPixels], i(x), i(y), i(w), i(h), uintptr(format), uintptr(typ), uintptr(ptr(pix)))
		return
	}
	call(g.procs[fReadPixels], i(x), i(y), i(w), i(h), uintptr(format), uintptr(typ), p)
}

func (g *GL) PixelStorei(name uint32, v int) { call(g.procs[fPixelStorei], uintptr(name), i(v)) }
func (g *GL) Flush()                         { call(g.procs[fFlush]) }
func (g *GL) Finish()                        { call(g.procs[fFinish]) }
func (g *GL) FrontFace(mode uint32)          { call(g.procs[fFrontFace], uintptr(mode)) }
func (g *GL) PrimitiveRestartIndex(n uint32) { call(g.procs[fPrimitiveRestartIndex], uintptr(n)) }
func (g *GL) DisableVertexAttribArray(n int) { call(g.procs[fDisableVertexAttribArray], i(n)) }

func (g *GL) BlendEquationSeparate(rgb, alpha uint32) {
	call(g.procs[fBlendEquationSeparate], uintptr(rgb), uintptr(alpha))
}

func (g *GL) BlendFuncSeparate(srcRGB, dstRGB, srcAlpha, dstAlpha uint32) {
	call(g.procs[fBlendFuncSeparate], uintptr(srcRGB), uintptr(dstRGB), uintptr(srcAlpha), uintptr(dstAlpha))
}

func (g *GL) StencilFuncSeparate(face, f uint32, ref int, mask uint32) {
	call(g.procs[fStencilFuncSeparate], uintptr(face), uintptr(f), i(ref), uintptr(mask))
}

func (g *GL) StencilMaskSeparate(face, mask uint32) {
	call(g.procs[fStencilMaskSeparate], uintptr(face), uintptr(mask))
}

func (g *GL) StencilOpSeparate(face, fail, zfail, zpass uint32) {
	call(g.procs[fStencilOpSeparate], uintptr(face), uintptr(fail), uintptr(zfail), uintptr(zpass))
}

func (g *GL) BindBufferBase(target uint32, index int, buf uint32) {
	call(g.procs[fBindBufferBase], uintptr(target), i(index), uintptr(buf))
}

func (g *GL) BindBufferRange(target uint32, index int, buf uint32, offset, size int) {
	call(g.procs[fBindBufferRange], uintptr(target), i(index), uintptr(buf), uintptr(offset), uintptr(size))
}

func (g *GL) CopyBufferSubData(from, to uint32, fromOffset, toOffset, size int) {
	call(g.procs[fCopyBufferSubData], uintptr(from), uintptr(to), uintptr(fromOffset), uintptr(toOffset), uintptr(size))
}

func (g *GL) GetBufferSubData(target uint32, offset int, data []byte) {
	call(g.procs[fGetBufferSubData], uintptr(target), uintptr(offset), uintptr(len(data)), uintptr(ptr(data)))
}

func (g *GL) VertexAttribIPointer(n, size int, typ uint32, stride, offset int) {
	call(g.procs[fVertexAttribIPointer], i(n), i(size), uintptr(typ), i(stride), uintptr(offset))
}

func (g *GL) VertexAttrib4f(n int, v [4]float32) {
	call(g.procs[fVertexAttrib4fv], i(n), uintptr(unsafe.Pointer(&v)))
}

func (g *GL) VertexAttribI4i(n int, v [4]int32) {
	call(g.procs[fVertexAttribI4iv], i(n), uintptr(unsafe.Pointer(&v)))
}

func (g *GL) VertexAttribI4ui(n int, v [4]uint32) {
	call(g.procs[fVertexAttribI4uiv], i(n), uintptr(unsafe.Pointer(&v)))
}

// Uniformfv sets the elements of a uniform of vectors of size 1 to 4
func (g *GL) Uniformfv(loc, size int, v []float32) {
	f := [...]int{fUniform1fv, fUniform2fv, fUniform3fv, fUniform4fv}[size-1]
	call(g.procs[f], i(loc), i(len(v)/size), uintptr(at(v)))
}

func (g *GL) Uniformiv(loc, size int, v []int32) {
	f := [...]int{fUniform1iv, fUniform2iv, fUniform3iv, fUniform4iv}[size-1]
	call(g.procs[f], i(loc), i(len(v)/size), uintptr(at(v)))
}

func (g *GL) Uniformuiv(loc, size int, v []uint32) {
	f := [...]int{fUniform1uiv, fUniform2uiv, fUniform3uiv, fUniform4uiv}[size-1]
	call(g.procs[f], i(loc), i(len(v)/size), uintptr(at(v)))
}

// UniformMatrixfv sets the elements of a uniform of matrices
func (g *GL) UniformMatrixfv(loc, cols, rows int, transpose bool, v []float32) {
	f := [3][3]int{
		{fUniformMatrix2fv, fUniformMatrix2x3fv, fUniformMatrix2x4fv},
		{fUniformMatrix3x2fv, fUniformMatrix3fv, fUniformMatrix3x4fv},
		{fUniformMatrix4x2fv, fUniformMatrix4x3fv, fUniformMatrix4fv},
	}[cols-2][rows-2]
	call(g.procs[f], i(loc), i(len(v)/(cols*rows)), b(transpose), uintptr(at(v)))
}

func (g *GL) GetUniformfv(program uint32, loc int, v []float32) {
	call(g.procs[fGetUniformfv], uintptr(program), i(loc), uintptr(at(v)))
}

func (g *GL) GetUniformiv(program uint32, loc int, v []int32) {
	call(g.procs[fGetUniformiv], uintptr(program), i(loc), uintptr(at(v)))
}

func (g *GL) GetUniformuiv(program uint32, loc int, v []uint32) {
	call(g.procs[fGetUniformuiv], uintptr(program), i(loc), uintptr(at(v)))
}

func (g *GL) GetIntegerv(name uint32, v []int32) {
	call(g.procs[fGetIntegerv], uintptr(name), uintptr(at(v)))
}
func (g *GL) GetFloatv(name uint32, v []float32) {
	call(g.procs[fGetFloatv], uintptr(name), uintptr(at(v)))
}

// Extensions are the names of the extensions the driver has
func (g *GL) Extensions() []string {
	const numExtensions, extensions = 0x821D, 0x1F03
	var list []string
	for k := range g.getInt(numExtensions) {
		list = append(list, goString(call(g.procs[fGetStringi], extensions, i(k))))
	}
	return list
}

func (g *GL) TexImage3D(target uint32, level, internal, w, h, d int, format, typ uint32, pix []byte) {
	call(g.procs[fTexImage3D], uintptr(target), i(level), i(internal), i(w), i(h), i(d), 0, uintptr(format), uintptr(typ), uintptr(ptr(pix)))
}

func (g *GL) TexSubImage3D(target uint32, level, x, y, z, w, h, d int, format, typ uint32, pix []byte) {
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		call(g.procs[fTexSubImage3D], uintptr(target), i(level), i(x), i(y), i(z), i(w), i(h), i(d), uintptr(format)|uintptr(typ)<<32, uintptr(ptr(pix)))
		return
	}
	call(g.procs[fTexSubImage3D], uintptr(target), i(level), i(x), i(y), i(z), i(w), i(h), i(d), uintptr(format), uintptr(typ), uintptr(ptr(pix)))
}

func (g *GL) CompressedTexImage2D(target uint32, level int, format uint32, w, h int, data []byte) {
	call(g.procs[fCompressedTexImage2D], uintptr(target), i(level), uintptr(format), i(w), i(h), 0, i(len(data)), uintptr(ptr(data)))
}

func (g *GL) CompressedTexSubImage2D(target uint32, level, x, y, w, h int, format uint32, data []byte) {
	call(g.procs[fCompressedTexSubImage2D], uintptr(target), i(level), i(x), i(y), i(w), i(h), uintptr(format), i(len(data)), uintptr(ptr(data)))
}

func (g *GL) CompressedTexImage3D(target uint32, level int, format uint32, w, h, d int, data []byte) {
	call(g.procs[fCompressedTexImage3D], uintptr(target), i(level), uintptr(format), i(w), i(h), i(d), 0, i(len(data)), uintptr(ptr(data)))
}

func (g *GL) CompressedTexSubImage3D(target uint32, level, x, y, z, w, h, d int, format uint32, data []byte) {
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		call(g.procs[fCompressedTexSubImage3D], uintptr(target), i(level), i(x), i(y), i(z), i(w), i(h), i(d), uintptr(format)|i(len(data))<<32, uintptr(ptr(data)))
		return
	}
	call(g.procs[fCompressedTexSubImage3D], uintptr(target), i(level), i(x), i(y), i(z), i(w), i(h), i(d), uintptr(format), i(len(data)), uintptr(ptr(data)))
}

func (g *GL) CopyTexSubImage2D(target uint32, level, toX, toY, x, y, w, h int) {
	call(g.procs[fCopyTexSubImage2D], uintptr(target), i(level), i(toX), i(toY), i(x), i(y), i(w), i(h))
}

func (g *GL) CopyTexSubImage3D(target uint32, level, toX, toY, toZ, x, y, w, h int) {
	call(g.procs[fCopyTexSubImage3D], uintptr(target), i(level), i(toX), i(toY), i(toZ), i(x), i(y), i(w), i(h))
}

func (g *GL) BeginTransformFeedback(mode uint32) {
	call(g.procs[fBeginTransformFeedback], uintptr(mode))
}
func (g *GL) EndTransformFeedback() { call(g.procs[fEndTransformFeedback]) }

// TransformFeedbackVaryings is to be called before LinkProgram
func (g *GL) TransformFeedbackVaryings(program uint32, names []string, mode uint32) {
	list := make([]*byte, len(names))
	for k, n := range names {
		s := append([]byte(n), 0)
		list[k] = &s[0]
	}
	call(g.procs[fTransformFeedbackVaryings], uintptr(program), i(len(list)), uintptr(at(list)), uintptr(mode))
	runtime.KeepAlive(list)
}

// FenceSync is a mark in the work given to the video card; it is to be deleted
func (g *GL) FenceSync() uintptr   { return call(g.procs[fFenceSync], 0x9117, 0) }
func (g *GL) DeleteSync(s uintptr) { call(g.procs[fDeleteSync], s) }

// ClientWaitSync waits for a mark, at most so many nanoseconds, and reports
// whether the work before it is done
func (g *GL) ClientWaitSync(s uintptr, flush bool, ns uint64) bool {
	r := uint32(call(g.procs[fClientWaitSync], s, b(flush), uintptr(ns)))
	return r == 0x911A || r == 0x911C // ALREADY_SIGNALED, CONDITION_SATISFIED
}
