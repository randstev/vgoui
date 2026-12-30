package platform

// Pure-Go Cocoa/AppKit/CoreGraphics bindings for native_window_darwin.go,
// utils_darwin.go and filedialog_darwin.go, loaded at runtime via purego
// (dlopen/dlsym) and purego/objc (Objective-C runtime message sends, block
// creation, and runtime class registration) instead of cgo. This lets the
// package cross-compile with CGO_ENABLED=0 (no C compiler or Xcode command
// line tools needed at build time); AppKit itself still has to be present on
// the machine that actually runs the resulting binary, same as before (it's
// part of every macOS install). This is the darwin equivalent of
// xlib_linux.go, and replaces what used to be window.h/window.m.
//
// Two Objective-C classes are registered at runtime with objc.RegisterClass,
// replacing window.m's GoPaintView/AppDelegate: XGPaintView (an NSView
// subclass hosting the software framebuffer and all input) and
// XGAppDelegate (NSApplicationDelegate + NSWindowDelegate). Their methods
// are plain Go closures - since there's no cgo boundary anymore, they call
// straight into utils_darwin.go's go_on_* functions, no //export bridge
// needed.
//
// Object lifetime: this file follows plain MRC (manual retain/release, no
// ARC - purego doesn't have a compiler pass to insert retain/release calls).
// Anything alloc/init'd and kept in one of the cocoa* maps below owns the
// +1 reference that alloc/init returns; that reference is released exactly
// once, in xgWindowWillClose/stopTimer/updateTrackingAreas, to avoid both
// leaks and over-release crashes. Autoreleased convenience-constructor
// objects (openPanel, arrowCursor, stringWithUTF8String:, ...) need no
// explicit handling since we never own them.
//
// Struct layouts (nsPoint/nsSize/nsRect) mirror NSGeometry.h/CGGeometry.h
// field-for-field (both NSRect and CGRect are the same layout on 64-bit),
// matching the same "field order must match the C ABI" rule xlib_linux.go's
// header comment calls out for X11 structs - purego supports struct-by-value
// args/returns on darwin amd64/arm64 as long as the Go struct mirrors it.

import (
	"math"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

/////////////////////////////////////////////////////
// Geometry

type nsPoint struct{ X, Y float64 }
type nsSize struct{ Width, Height float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

func nsRectIntersection(a, b nsRect) nsRect {
	x1 := math.Max(a.Origin.X, b.Origin.X)
	y1 := math.Max(a.Origin.Y, b.Origin.Y)
	x2 := math.Min(a.Origin.X+a.Size.Width, b.Origin.X+b.Size.Width)
	y2 := math.Min(a.Origin.Y+a.Size.Height, b.Origin.Y+b.Size.Height)
	if x2 < x1 || y2 < y1 {
		return nsRect{}
	}
	return nsRect{nsPoint{x1, y1}, nsSize{x2 - x1, y2 - y1}}
}

/////////////////////////////////////////////////////
// Constants (AppKit/CoreGraphics headers)

const (
	nsApplicationActivationPolicyRegular = 0

	nsWindowStyleMaskTitled         = 1 << 0
	nsWindowStyleMaskClosable       = 1 << 1
	nsWindowStyleMaskMiniaturizable = 1 << 2
	nsWindowStyleMaskResizable      = 1 << 3

	nsBackingStoreBuffered = 2

	nsEventModifierFlagCapsLock = 1 << 16
	nsEventModifierFlagShift    = 1 << 17
	nsEventModifierFlagControl  = 1 << 18
	nsEventModifierFlagOption   = 1 << 19
	nsEventModifierFlagCommand  = 1 << 20
	nsEventModifierFlagFunction = 1 << 23

	nsTrackingMouseEnteredAndExited = 0x01
	nsTrackingMouseMoved            = 0x02
	nsTrackingActiveAlways          = 0x80
	nsTrackingInVisibleRect         = 0x200

	nsWindowMiniaturizeButton = 1
	nsWindowZoomButton        = 2

	nsModalResponseOK = 1

	nsDragOperationNone = 0
	nsDragOperationCopy = 1

	cgImageAlphaPremultipliedLast = 1
	cgBitmapByteOrder32Big        = 4 << 12
	cgRenderingIntentDefault      = 0
)

/////////////////////////////////////////////////////
// Selectors (safe as package-level var initializers: RegisterName only
// needs libobjc, which the objc package itself loads on import).

var (
	selAlloc   = objc.RegisterName("alloc")
	selInit    = objc.RegisterName("init")
	selRetain  = objc.RegisterName("retain")
	selRelease = objc.RegisterName("release")

	selSharedApplication         = objc.RegisterName("sharedApplication")
	selSetActivationPolicy       = objc.RegisterName("setActivationPolicy:")
	selSetDelegate               = objc.RegisterName("setDelegate:")
	selActivateIgnoringOtherApps = objc.RegisterName("activateIgnoringOtherApps:")
	selSetTolerance              = objc.RegisterName("setTolerance:")
	selRun                       = objc.RegisterName("run")
	selStop                      = objc.RegisterName("stop:")
	selNextEventMatchingMask     = objc.RegisterName("nextEventMatchingMask:untilDate:inMode:dequeue:")
	selSendEvent                 = objc.RegisterName("sendEvent:")
	selPostEventAtStart          = objc.RegisterName("postEvent:atStart:")
	selDistantFuture             = objc.RegisterName("distantFuture")
	selOtherEventWithType        = objc.RegisterName("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:")
	selModalWindow               = objc.RegisterName("modalWindow")
	selStopModal                 = objc.RegisterName("stopModal")
	selSetApplicationIconImage   = objc.RegisterName("setApplicationIconImage:")

	selInitWithContentRectStyleMaskBackingDefer = objc.RegisterName("initWithContentRect:styleMask:backing:defer:")
	selSetContentView                           = objc.RegisterName("setContentView:")
	selContentView                              = objc.RegisterName("contentView")
	selSetTitle                                 = objc.RegisterName("setTitle:")
	selWindowNumber                             = objc.RegisterName("windowNumber")
	selMakeKeyAndOrderFront                     = objc.RegisterName("makeKeyAndOrderFront:")
	selClose                                    = objc.RegisterName("close")
	selFrame                                    = objc.RegisterName("frame")
	selSetFrameDisplayAnimate                   = objc.RegisterName("setFrame:display:animate:")
	selScreen                                   = objc.RegisterName("screen")
	selContentLayoutRect                        = objc.RegisterName("contentLayoutRect")
	selSetContentSize                           = objc.RegisterName("setContentSize:")
	selSetContentMinSize                        = objc.RegisterName("setContentMinSize:")
	selMiniaturize                              = objc.RegisterName("miniaturize:")
	selZoom                                     = objc.RegisterName("zoom:")
	selIsMiniaturized                           = objc.RegisterName("isMiniaturized")
	selDeminiaturize                            = objc.RegisterName("deminiaturize:")
	selWindowDidMiniaturize                     = objc.RegisterName("windowDidMiniaturize:")
	selIsZoomed                                 = objc.RegisterName("isZoomed")
	selIsKeyWindow                              = objc.RegisterName("isKeyWindow")
	selStyleMask                                = objc.RegisterName("styleMask")
	selSetStyleMask                             = objc.RegisterName("setStyleMask:")
	selStandardWindowButton                     = objc.RegisterName("standardWindowButton:")
	selSetHidden                                = objc.RegisterName("setHidden:")
	selSetAllowsAutomaticWindowTabbing          = objc.RegisterName("setAllowsAutomaticWindowTabbing:")
	selIsVisible                                = objc.RegisterName("isVisible")
	selSetFrameOrigin                           = objc.RegisterName("setFrameOrigin:")
	selSetAnimationBehavior                     = objc.RegisterName("setAnimationBehavior:")
	selSetCollectionBehavior                    = objc.RegisterName("setCollectionBehavior:")

	selInitWithFrame                    = objc.RegisterName("initWithFrame:")
	selSetFrameSize                     = objc.RegisterName("setFrameSize:")
	selBounds                           = objc.RegisterName("bounds")
	selWindow                           = objc.RegisterName("window")
	selConvertRectFromView              = objc.RegisterName("convertRect:fromView:")
	selConvertPointFromView             = objc.RegisterName("convertPoint:fromView:")
	selAddTrackingArea                  = objc.RegisterName("addTrackingArea:")
	selRemoveTrackingArea               = objc.RegisterName("removeTrackingArea:")
	selInitWithRectOptionsOwnerUserInfo = objc.RegisterName("initWithRect:options:owner:userInfo:")
	selSetNeedsDisplay                  = objc.RegisterName("setNeedsDisplay:")

	selCharacters       = objc.RegisterName("characters")
	selLength           = objc.RegisterName("length")
	selCharacterAtIndex = objc.RegisterName("characterAtIndex:")
	selKeyCode          = objc.RegisterName("keyCode")
	selModifierFlags    = objc.RegisterName("modifierFlags")
	selClickCount       = objc.RegisterName("clickCount")
	selLocationInWindow = objc.RegisterName("locationInWindow")
	selScrollingDeltaX  = objc.RegisterName("scrollingDeltaX")
	selScrollingDeltaY  = objc.RegisterName("scrollingDeltaY")
	selHasPreciseDeltas = objc.RegisterName("hasPreciseScrollingDeltas")
	selButtonNumber     = objc.RegisterName("buttonNumber")
	selEventSubtype     = objc.RegisterName("subtype")
	selPressure         = objc.RegisterName("pressure")
	selPointingDevice   = objc.RegisterName("pointingDeviceType")
	selEntersProximity  = objc.RegisterName("isEnteringProximity")
	selCharsNoModifiers = objc.RegisterName("charactersIgnoringModifiers")
	selObject           = objc.RegisterName("object")

	selStringWithUTF8String = objc.RegisterName("stringWithUTF8String:")
	selUTF8String           = objc.RegisterName("UTF8String")

	selMainScreen   = objc.RegisterName("mainScreen")
	selScreens      = objc.RegisterName("screens")
	selVisibleFrame = objc.RegisterName("visibleFrame")

	selArrowCursor           = objc.RegisterName("arrowCursor")
	selPointingHandCursor    = objc.RegisterName("pointingHandCursor")
	selResizeLeftRightCursor = objc.RegisterName("resizeLeftRightCursor")
	selResizeUpDownCursor    = objc.RegisterName("resizeUpDownCursor")
	selIBeamCursor           = objc.RegisterName("IBeamCursor")
	selCrosshairCursor       = objc.RegisterName("crosshairCursor")
	selOpenHandCursor        = objc.RegisterName("openHandCursor")
	selSet                   = objc.RegisterName("set")

	selInitWithBitmapDataPlanes = objc.RegisterName("initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:")
	selBitmapData               = objc.RegisterName("bitmapData")
	selInitWithSize             = objc.RegisterName("initWithSize:")
	selAddRepresentation        = objc.RegisterName("addRepresentation:")

	selCurrentContext = objc.RegisterName("currentContext")
	selCGContext      = objc.RegisterName("CGContext")

	selTimerWithTimeIntervalRepeatsBlock = objc.RegisterName("timerWithTimeInterval:repeats:block:")
	selInvalidate                        = objc.RegisterName("invalidate")
	selMainRunLoop                       = objc.RegisterName("mainRunLoop")
	selAddTimerForMode                   = objc.RegisterName("addTimer:forMode:")

	selIsMainThread = objc.RegisterName("isMainThread")

	selOpenPanel                  = objc.RegisterName("openPanel")
	selSavePanel                  = objc.RegisterName("savePanel")
	selSetCanChooseFiles          = objc.RegisterName("setCanChooseFiles:")
	selSetCanChooseDirectories    = objc.RegisterName("setCanChooseDirectories:")
	selSetCanCreateDirectories    = objc.RegisterName("setCanCreateDirectories:")
	selSetAllowsMultipleSelection = objc.RegisterName("setAllowsMultipleSelection:")
	selSetDirectoryURL            = objc.RegisterName("setDirectoryURL:")
	selSetNameFieldStringValue    = objc.RegisterName("setNameFieldStringValue:")
	selSetAllowedFileTypes        = objc.RegisterName("setAllowedFileTypes:")
	selSetAllowedContentTypes     = objc.RegisterName("setAllowedContentTypes:")
	selTypeWithExtension          = objc.RegisterName("typeWithFilenameExtension:")
	selRunModal                   = objc.RegisterName("runModal")
	selURLs                       = objc.RegisterName("URLs")
	selURL                        = objc.RegisterName("URL")
	selPath                       = objc.RegisterName("path")
	selCount                      = objc.RegisterName("count")
	selObjectAtIndex              = objc.RegisterName("objectAtIndex:")
	selAddObject                  = objc.RegisterName("addObject:")
	selFileURLWithPath            = objc.RegisterName("fileURLWithPath:")

	selApplicationShouldTerminateAfterLastWindowClosed = objc.RegisterName("applicationShouldTerminateAfterLastWindowClosed:")
	selApplicationShouldTerminate                      = objc.RegisterName("applicationShouldTerminate:")
	selApplicationShouldHandleReopen                   = objc.RegisterName("applicationShouldHandleReopen:hasVisibleWindows:")
	selWindowDidMove                                   = objc.RegisterName("windowDidMove:")
	selWindowShouldClose                               = objc.RegisterName("windowShouldClose:")
	selWindowShouldZoomToFrame                         = objc.RegisterName("windowShouldZoom:toFrame:")
	selWindowWillClose                                 = objc.RegisterName("windowWillClose:")
	selWindowDidResignKey                              = objc.RegisterName("windowDidResignKey:")
	selWindowDidBecomeKey                              = objc.RegisterName("windowDidBecomeKey:")

	selAcceptsFirstResponder = objc.RegisterName("acceptsFirstResponder")
	selBecomeFirstResponder  = objc.RegisterName("becomeFirstResponder")
	selKeyUp                 = objc.RegisterName("keyUp:")
	selKeyDown               = objc.RegisterName("keyDown:")
	selFlagsChanged          = objc.RegisterName("flagsChanged:")
	selMouseDown             = objc.RegisterName("mouseDown:")
	selRightMouseDown        = objc.RegisterName("rightMouseDown:")
	selOtherMouseDown        = objc.RegisterName("otherMouseDown:")
	selMouseUp               = objc.RegisterName("mouseUp:")
	selRightMouseUp          = objc.RegisterName("rightMouseUp:")
	selOtherMouseUp          = objc.RegisterName("otherMouseUp:")
	selMouseMoved            = objc.RegisterName("mouseMoved:")
	selMouseDragged          = objc.RegisterName("mouseDragged:")
	selRightMouseDragged     = objc.RegisterName("rightMouseDragged:")
	selOtherMouseDragged     = objc.RegisterName("otherMouseDragged:")
	selMagnify               = objc.RegisterName("magnifyWithEvent:")
	selMagnification         = objc.RegisterName("magnification")
	selTabletProximity       = objc.RegisterName("tabletProximity:")
	selScrollWheel           = objc.RegisterName("scrollWheel:")
	selMouseEntered          = objc.RegisterName("mouseEntered:")
	selMouseExited           = objc.RegisterName("mouseExited:")
	selUpdateTrackingAreas   = objc.RegisterName("updateTrackingAreas")
	selIsFlipped             = objc.RegisterName("isFlipped")
	selDrawRect              = objc.RegisterName("drawRect:")

	selBackingScaleFactor             = objc.RegisterName("backingScaleFactor")
	selViewDidChangeBackingProperties = objc.RegisterName("viewDidChangeBackingProperties")

	selRegisterForDraggedTypes      = objc.RegisterName("registerForDraggedTypes:")
	selDraggingEntered              = objc.RegisterName("draggingEntered:")
	selDraggingUpdated              = objc.RegisterName("draggingUpdated:")
	selPerformDragOperation         = objc.RegisterName("performDragOperation:")
	selDraggingPasteboard           = objc.RegisterName("draggingPasteboard")
	selDraggingLocation             = objc.RegisterName("draggingLocation")
	selReadObjectsForClassesOptions = objc.RegisterName("readObjectsForClasses:options:")
	selIsFileURL                    = objc.RegisterName("isFileURL")
)

/////////////////////////////////////////////////////
// Classes and library handles (filled in by init(), NOT var initializers:
// GetClass needs AppKit dlopen'd first, which only happens inside init()).

var (
	clsNSApplication     objc.Class
	clsNSWindow          objc.Class
	clsNSString          objc.Class
	clsNSScreen          objc.Class
	clsNSCursor          objc.Class
	clsNSBitmapImageRep  objc.Class
	clsNSImage           objc.Class
	clsNSGraphicsContext objc.Class
	clsNSTimer           objc.Class
	clsNSRunLoop         objc.Class
	clsNSDate            objc.Class
	clsNSEvent           objc.Class
	clsNSThread          objc.Class
	clsNSTrackingArea    objc.Class
	clsNSOpenPanel       objc.Class
	clsNSSavePanel       objc.Class
	clsNSURL             objc.Class
	clsNSMutableArray    objc.Class

	xgAppDelegateClass objc.Class
	xgPaintViewClass   objc.Class
)

var (
	cgColorSpaceCreateDeviceRGB  func() uintptr
	cgDataProviderCreateWithData func(info uintptr, data unsafe.Pointer, size uintptr, releaseData uintptr) uintptr
	cgImageCreate                func(width, height, bitsPerComponent, bitsPerPixel, bytesPerRow uintptr, space uintptr, bitmapInfo uint32, provider uintptr, decode uintptr, shouldInterpolate bool, intent int32) uintptr
	cgContextDrawImage           func(ctx uintptr, rect nsRect, image uintptr)
	cgContextSetRGBFillColor     func(ctx uintptr, r, g, b, a float64)
	cgContextFillRect            func(ctx uintptr, rect nsRect)
	cgContextSaveGState          func(ctx uintptr)
	cgContextRestoreGState       func(ctx uintptr)
	cgImageRelease               func(image uintptr)
	cgDataProviderRelease        func(provider uintptr)
	cgColorSpaceRelease          func(space uintptr)

	cgDataProviderCreateWithCFData func(data uintptr) uintptr
	cfDataCreateFn                 func(allocator uintptr, bytes unsafe.Pointer, length int) uintptr
	cfReleaseFn                    func(cf uintptr)

	objcAutoreleasePoolPushFn func() uintptr
	objcAutoreleasePoolPopFn  func(ctx uintptr)

	libcStrlen func(ptr uintptr) uintptr

	nsBeepFn func()
)

func init() {
	appKitHandle, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&nsBeepFn, appKitHandle, "NSBeep")
	purego.RegisterLibFunc(&nsPostNotification, appKitHandle, "NSAccessibilityPostNotification")
	purego.RegisterLibFunc(&nsPostNotificationInfo, appKitHandle, "NSAccessibilityPostNotificationWithUserInfo")
	purego.RegisterLibFunc(&nsRoleDescription, appKitHandle, "NSAccessibilityRoleDescription")
	purego.RegisterLibFunc(&nsActionDescription, appKitHandle, "NSAccessibilityActionDescription")
	// of the types of files; since macOS 11
	purego.Dlopen("/System/Library/Frameworks/UniformTypeIdentifiers.framework/UniformTypeIdentifiers", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		panic(err)
	}
	cgHandle, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	libSystemHandle, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	libobjcHandle, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}

	purego.RegisterLibFunc(&cgColorSpaceCreateDeviceRGB, cgHandle, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&cgDataProviderCreateWithData, cgHandle, "CGDataProviderCreateWithData")
	purego.RegisterLibFunc(&cgImageCreate, cgHandle, "CGImageCreate")
	purego.RegisterLibFunc(&cgContextDrawImage, cgHandle, "CGContextDrawImage")
	purego.RegisterLibFunc(&cgContextSetRGBFillColor, cgHandle, "CGContextSetRGBFillColor")
	purego.RegisterLibFunc(&cgContextFillRect, cgHandle, "CGContextFillRect")
	purego.RegisterLibFunc(&cgContextSaveGState, cgHandle, "CGContextSaveGState")
	purego.RegisterLibFunc(&cgContextRestoreGState, cgHandle, "CGContextRestoreGState")
	purego.RegisterLibFunc(&cgImageRelease, cgHandle, "CGImageRelease")
	purego.RegisterLibFunc(&cgDataProviderRelease, cgHandle, "CGDataProviderRelease")
	purego.RegisterLibFunc(&cgColorSpaceRelease, cgHandle, "CGColorSpaceRelease")
	purego.RegisterLibFunc(&cgDataProviderCreateWithCFData, cgHandle, "CGDataProviderCreateWithCFData")

	cfHandle, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&cfDataCreateFn, cfHandle, "CFDataCreate")
	purego.RegisterLibFunc(&cfReleaseFn, cfHandle, "CFRelease")
	loadPosted(cfHandle)

	purego.RegisterLibFunc(&libcStrlen, libSystemHandle, "strlen")

	purego.RegisterLibFunc(&objcAutoreleasePoolPushFn, libobjcHandle, "objc_autoreleasePoolPush")
	purego.RegisterLibFunc(&objcAutoreleasePoolPopFn, libobjcHandle, "objc_autoreleasePoolPop")

	clsNSApplication = objc.GetClass("NSApplication")
	clsNSWindow = objc.GetClass("NSWindow")
	clsNSString = objc.GetClass("NSString")
	clsNSScreen = objc.GetClass("NSScreen")
	clsNSCursor = objc.GetClass("NSCursor")
	clsNSBitmapImageRep = objc.GetClass("NSBitmapImageRep")
	clsNSImage = objc.GetClass("NSImage")
	clsNSGraphicsContext = objc.GetClass("NSGraphicsContext")
	clsNSTimer = objc.GetClass("NSTimer")
	clsNSRunLoop = objc.GetClass("NSRunLoop")
	clsNSDate = objc.GetClass("NSDate")
	clsNSEvent = objc.GetClass("NSEvent")
	clsNSThread = objc.GetClass("NSThread")
	clsNSTrackingArea = objc.GetClass("NSTrackingArea")
	clsNSOpenPanel = objc.GetClass("NSOpenPanel")
	clsNSSavePanel = objc.GetClass("NSSavePanel")
	clsNSURL = objc.GetClass("NSURL")
	clsNSMutableArray = objc.GetClass("NSMutableArray")
	clsNSDraggingItem = objc.GetClass("NSDraggingItem")
	clsNSWorkspace = objc.GetClass("NSWorkspace")

	registerXgClasses()
}

/////////////////////////////////////////////////////
// Registries - replace window.m's NSMutableDictionary windowMap/timers with
// plain Go maps, keyed the same way (by windowNumber, i.e. windowId).
// Mutated only from the real Cocoa main thread (either called directly from
// an AppKit callback, which AppKit always invokes on main, or funneled there
// via runOnMainSync/dispatchAsyncMain below), same invariant window.m relied
// on for its unsynchronized NSMutableDictionary.

var cocoaWindows = map[int]objc.ID{}           // windowId -> NSWindow
var cocoaDelegates = map[int]objc.ID{}         // windowId -> XGAppDelegate (also the window's delegate)
var cocoaTimers = map[int]objc.ID{}            // windowId -> NSTimer
var cocoaTrackingAreas = map[objc.ID]objc.ID{} // XGPaintView -> its current NSTrackingArea

func wndID(win objc.ID) windowId {
	if win == 0 {
		return -1
	}
	return windowId(objc.Send[int](win, selWindowNumber))
}

/////////////////////////////////////////////////////
// Main-thread dispatch and autorelease pools

// isMainThread mirrors window.m's [NSThread isMainThread] checks.
func isMainThread() bool {
	return objc.Send[bool](objc.ID(clsNSThread), selIsMainThread)
}

// runOnMainSync runs fn on the main thread and waits for it
func runOnMainSync(fn func()) { RunOnUIThread(fn) }

// dispatchAsyncMain runs fn on the main thread after what it does now
func dispatchAsyncMain(fn func()) { postToUIThread(fn) }

// newCGImageRGBA makes a CGImage of the RGBA pixels of buf. The pixels are
// copied into a CFData the image owns: CoreGraphics may read them after
// drawRect returns (deferred drawing), when buf - Go memory, referenced by
// nothing the GC sees - may be freed already. 0 if out of memory.
func newCGImageRGBA(buf []byte, width, height int, colorSpace uintptr) uintptr {
	data := cfDataCreateFn(0, unsafe.Pointer(&buf[0]), len(buf))
	runtime.KeepAlive(buf)
	if data == 0 {
		return 0
	}
	provider := cgDataProviderCreateWithCFData(data)
	cfReleaseFn(data) // the provider keeps it
	if provider == 0 {
		return 0
	}
	image := cgImageCreate(uintptr(width), uintptr(height), 8, 32, uintptr(width*4), colorSpace,
		cgImageAlphaPremultipliedLast|cgBitmapByteOrder32Big, provider, 0, false, cgRenderingIntentDefault)
	cgDataProviderRelease(provider) // the image keeps it
	return image
}

// withAutoreleasePool runs fn with a pool of its own. A pool belongs to the
// thread that made it, and a goroutine may go on on another one.
func withAutoreleasePool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx := objcAutoreleasePoolPushFn()
	defer objcAutoreleasePoolPopFn(ctx)
	fn()
}

/////////////////////////////////////////////////////
// String conversions (no cgo, so no C.GoString - decode UTF8String's
// returned const char* by hand instead)

func cGoString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	n := libcStrlen(ptr)
	b := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), n)
	return string(b)
}

func nsStringToGo(s objc.ID) string {
	if s == 0 {
		return ""
	}
	return cGoString(objc.Send[uintptr](s, selUTF8String))
}

func goStringToNS(s string) objc.ID {
	// stringWithUTF8String: returns nil for bad UTF-8, and setters of
	// AppKit throw on nil; a 0 byte would end the string
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "\uFFFD")
	}
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	return objc.ID(clsNSString).Send(selStringWithUTF8String, s)
}

/////////////////////////////////////////////////////
// Window geometry helpers (mirror window.m's VGOUI_WindowTopOriginY /
// VGOUI_ReportClientSizeToGo / VGOUI_DrawableRectInContentView)

// windowTopOriginY is the top of the window in global top-down coordinates
// (see cocoaToTopDownY), as setWindowPosition takes it
func windowTopOriginY(win objc.ID) int {
	if win == 0 {
		return -1
	}
	frame := objc.Send[nsRect](win, selFrame)
	return int(cocoaToTopDownY(frame.Origin.Y + frame.Size.Height))
}

// reportClientSizeToGo pushes NSWindow.contentLayoutRect size to Go's
// OnResize (same as CreateWindow width/height on Mac).
func reportClientSizeToGo(id windowId, win objc.ID) {
	if win == 0 {
		return
	}
	lr := objc.Send[nsRect](win, selContentLayoutRect)
	w := int(math.Max(1, math.Floor(lr.Size.Width)))
	h := int(math.Max(1, math.Floor(lr.Size.Height)))
	go_on_resize(id, w, h)
}

// drawableRectInContentView: region the library actually paints - contentLayoutRect
// in contentView coords, clipped to the view's bounds.
func drawableRectInContentView(win, view objc.ID) nsRect {
	if view == 0 {
		return nsRect{}
	}
	if win == 0 {
		return objc.Send[nsRect](view, selBounds)
	}
	contentLayout := objc.Send[nsRect](win, selContentLayoutRect)
	converted := objc.Send[nsRect](view, selConvertRectFromView, contentLayout, objc.ID(0))
	bounds := objc.Send[nsRect](view, selBounds)
	drawable := nsRectIntersection(converted, bounds)
	if drawable.Size.Width < 1 || drawable.Size.Height < 1 {
		drawable = bounds
	}
	return drawable
}

/////////////////////////////////////////////////////
// XGAppDelegate: NSApplicationDelegate + NSWindowDelegate. Cocoa dispatches
// delegate methods via respondsToSelector:, so formal protocol conformance
// isn't required for AppKit to call these.

// The application never quits by itself when its windows close: as on
// Linux and Windows, Exec returns once its window is closed and the program
// goes on (and ends when main returns). AppKit also asks this when the last
// visible window is ordered out, e.g. a form hidden to the tray.
func xgAppShouldTerminateAfterLastWindowClosed(self objc.ID, _ objc.SEL, _ objc.ID) bool {
	return false
}

// NSApplicationTerminateReply
const (
	nsTerminateCancel = 0
	nsTerminateNow    = 1
)

// applicationShouldTerminate: is asked by Quit in the Dock menu, by logging
// out and by [NSApp terminate:]: terminate: would end the process at once,
// skipping the code after Exec. Instead the windows are asked to close, as
// by their close buttons (see requestQuit), and the program ends when its
// Exec returns.
func xgAppShouldTerminate(self objc.ID, _ objc.SEL, _ objc.ID) uint {
	if sessionEnding() {
		// Refusing would stop the user's logging out
		if requestSessionEnd() {
			return nsTerminateNow
		}
		return nsTerminateCancel
	}
	requestQuit()
	return nsTerminateCancel
}

// sessionEnding tells whether the program is asked to quit because the user
// logs out, or the computer restarts or shuts down: the Apple event has the
// reason then
func sessionEnding() bool {
	manager := objc.ID(objc.GetClass("NSAppleEventManager")).Send(objc.RegisterName("sharedAppleEventManager"))
	event := manager.Send(objc.RegisterName("currentAppleEvent"))
	if event == 0 {
		return false
	}
	reason := event.Send(objc.RegisterName("attributeDescriptorForKeyword:"), fourCC("why?"))
	if reason == 0 {
		return false
	}
	switch objc.Send[uint32](reason, objc.RegisterName("enumCodeValue")) {
	case fourCC("logo"), fourCC("rlgo"), fourCC("rest"), fourCC("rrst"), fourCC("shut"), fourCC("rsdn"):
		return true
	}
	return false
}

// xgAppShouldHandleReopen: the icon in the dock was pressed. A program whose
// windows are all hidden (in the tray) shows them.
func xgAppShouldHandleReopen(self objc.ID, _ objc.SEL, _ objc.ID, visible bool) bool {
	if !visible {
		showHidden()
	}
	return true
}

func xgWindowDidMove(self objc.ID, _ objc.SEL, notification objc.ID) {
	win := objc.Send[objc.ID](notification, selObject)
	id := wndID(win)
	frame := objc.Send[nsRect](win, selFrame)
	go_on_window_move(id, int(frame.Origin.X), windowTopOriginY(win))
}

func xgWindowShouldClose(self objc.ID, _ objc.SEL, sender objc.ID) bool {
	return go_on_close_request(wndID(sender))
}

// xgWindowDidMiniaturize: AppKit does not ask before it, so a window that
// must not be minimized comes back
func xgWindowDidMiniaturize(self objc.ID, _ objc.SEL, notification objc.ID) {
	win := objc.Send[objc.ID](notification, selObject)
	if go_on_minimize_request(wndID(win)) {
		win.Send(selDeminiaturize, objc.ID(0))
	}
}

// xgWindowShouldZoom comes before zoom: (Maximize, Restore, the green
// button, a double click on the title) animates the window to its new
// frame. The frame comes as four doubles: purego callbacks take no structs,
// and an NSRect is passed in four float registers.
func xgWindowShouldZoom(self objc.ID, _ objc.SEL, win objc.ID, _, _, _, _ float64) bool {
	go_on_will_zoom(wndID(win), !objc.Send[bool](win, selIsZoomed))
	return true
}

// xgWindowWillClose ends the nested modal loop of the window, if any, and
// if this was the modal window, stops the window's timer, notifies Go, then
// drops the window and its delegate (self) from our own bookkeeping maps -
// see the file-level comment on object lifetime.
//
// Deliberately NOT released: both a synchronous and a next-run-loop-tick
// deferred release (dispatchAsyncMain, mirroring go_on_window_will_close's
// own QuitApp call) reliably segfaulted deep inside AppKit - reproducibly
// when closing a modal window that itself had already hosted and closed a
// nested modal child. AppKit apparently keeps its own internal references to
// a just-closed window/its delegate alive for longer than either of those
// windows, in ways not fully predictable from outside its private internals
// (window ordering lists, the responder chain, key-window bookkeeping, ...).
// Leaking one NSWindow + one delegate object per window ever opened for the
// lifetime of the process is an acceptable trade for not crashing - it
// matches (or is more conservative than) the original cgo/window.m
// implementation, which never released its own per-window AppDelegate
// instances either (nothing ever balanced their +1 alloc).
func xgWindowWillClose(self objc.ID, _ objc.SEL, notification objc.ID) {
	win := objc.Send[objc.ID](notification, selObject)
	id := wndID(win)
	wid := int(id)

	nsApp := objc.ID(clsNSApplication).Send(selSharedApplication)
	if modalWin := objc.Send[objc.ID](nsApp, selModalWindow); modalWin == win {
		nsApp.Send(selStopModal)
	}

	stopTimer(id)
	go_on_window_will_close(id)
	presentWindowClosed(id)

	delete(cocoaDelegates, wid)
	delete(cocoaWindows, wid)
	forgetTextInput(wid)
}

// xgWindowDidResignKey: the window lost keyboard focus to another window
// or application.
func xgWindowDidResignKey(self objc.ID, _ objc.SEL, notification objc.ID) {
	win := objc.Send[objc.ID](notification, selObject)
	go_on_window_deactivate(wndID(win))
}

// xgWindowDidBecomeKey: the window got keyboard focus.
func xgWindowDidBecomeKey(self objc.ID, _ objc.SEL, notification objc.ID) {
	win := objc.Send[objc.ID](notification, selObject)
	go_on_window_activate(wndID(win))
}

/////////////////////////////////////////////////////
// XGPaintView: full-window content NSView hosting the software framebuffer
// and input.

// While the hidden text view takes the keys (the focus in a text box, see
// ime_darwin.go), a click on the view must not take the first responder
func xgViewAcceptsFirstResponder(self objc.ID, _ objc.SEL) bool {
	return !textInputIsActive(int(wndID(objc.Send[objc.ID](self, selWindow))))
}
func xgViewBecomeFirstResponder(self objc.ID, _ objc.SEL) bool { return true }
func xgViewIsFlipped(self objc.ID, _ objc.SEL) bool            { return false }

// Window chrome can change without our Resize call; always resync client
// size to Go.
//
// setFrameSize:'s real signature takes one NSSize struct arg, but
// purego.NewCallback (used for the C-calls-Go IMP direction, unlike the
// Go-calls-C Send/SendSuper direction) doesn't support struct-typed
// parameters, so the two fields are received as separate float64s instead -
// NSSize is all-float, so it decomposes into the same pair of FP argument
// registers either way. Reassembled into a struct only to hand back to
// SendSuper, which (being outbound) does support struct args.
func xgViewSetFrameSize(self objc.ID, cmd objc.SEL, width, height float64) {
	self.SendSuper(cmd, nsSize{width, height})
	win := objc.Send[objc.ID](self, selWindow)
	if win == 0 {
		return
	}
	reportClientSizeToGo(wndID(win), win)
}

var (
	selIsKeyWindowName = objc.RegisterName("isKeyWindow")
	selTypeName        = objc.RegisterName("type")
)

// nsEventTypeKeyDownValue is NSEventTypeKeyDown
const nsEventTypeKeyDownValue = 10

func xgViewKeyUp(self objc.ID, _ objc.SEL, event objc.ID) {
	keyTried = 0
	go_on_key_up(wndID(objc.Send[objc.ID](self, selWindow)), eventKey(event))
}

// keyTried is the event of a key with Cmd that the window was given by
// performKeyEquivalent: and did not take: the menus had it, and keyDown:
// does not give it again. An event is freed after its turn of the loop and
// another may get its address: its time tells them apart.
var (
	keyTried   objc.ID
	keyTriedAt float64
)

var selTimestamp = objc.RegisterName("timestamp")

// wasTried tells whether the window had the key already, by
// performKeyEquivalent:, and forgets it
func wasTried(event objc.ID) bool {
	tried := keyTried != 0 && event == keyTried && objc.Send[float64](event, selTimestamp) == keyTriedAt
	keyTried = 0
	return tried
}

// xgViewPerformKeyEquivalent gives a key with Cmd to the window before the
// menu bar: a text box copies on Cmd+C, the program's Shortcut sees the
// key; what they leave goes to the items of the menus
func xgViewPerformKeyEquivalent(self objc.ID, _ objc.SEL, event objc.ID) bool {
	win := objc.Send[objc.ID](self, selWindow)
	if win == 0 || !objc.Send[bool](win, selIsKeyWindowName) || objc.Send[uint](event, selTypeName) != nsEventTypeKeyDownValue {
		return false
	}
	if objc.Send[uint64](event, selModifierFlags)&nsEventModifierFlagCommand == 0 {
		return false
	}
	id := wndID(win)
	syncEventModifiers(id, event)
	if go_on_key_down(id, eventKey(event)) {
		keyTried = 0
		return true
	}
	keyTried, keyTriedAt = event, objc.Send[float64](event, selTimestamp)
	return false
}

// xgViewKeyDown reports the key, then its character - unless the key was
// handled (e.g. a shortcut) or is a command with Cmd or Ctrl
func xgViewKeyDown(self objc.ID, _ objc.SEL, event objc.ID) {
	if wasTried(event) {
		return
	}
	win := objc.Send[objc.ID](self, selWindow)
	id := wndID(win)
	syncEventModifiers(id, event) // they may have changed in another window
	if go_on_key_down(id, eventKey(event)) {
		return
	}
	flags := objc.Send[uint64](event, selModifierFlags)
	if flags&(nsEventModifierFlagCommand|nsEventModifierFlagControl) != 0 {
		return
	}
	for _, ch := range nsStringToGo(objc.Send[objc.ID](event, selCharacters)) {
		go_on_char(id, int(ch))
	}
}

// eventKey is the key of a keyboard event. A letter is what the layout has
// there (Dvorak, AZERTY), as Cmd with it is told by the letter; where the
// layout has none of the Latin ones (Russian), the key's place tells it.
func eventKey(event objc.ID) Key {
	key := ConvertMacOSKeyToXgKey(int(objc.Send[uint16](event, selKeyCode)))
	chars := objc.Send[objc.ID](event, selCharsNoModifiers)
	if objc.Send[int](chars, selLength) != 1 {
		return key
	}
	return layoutKey(key, rune(objc.Send[uint16](chars, selCharacterAtIndex, 0)))
}

func xgViewFlagsChanged(self objc.ID, _ objc.SEL, event objc.ID) {
	win := objc.Send[objc.ID](self, selWindow)
	syncEventModifiers(wndID(win), event)
}

// syncEventModifiers reports the modifier keys held during the event. Mouse
// events call it too: flagsChanged: only reaches the first responder of the
// key window, so a modifier pressed while it was elsewhere would be missed,
// and Shift/Ctrl+click wouldn't extend the selection.
func syncEventModifiers(id windowId, event objc.ID) {
	flags := objc.Send[uint64](event, selModifierFlags)
	go_on_modifier_change(id,
		flags&nsEventModifierFlagShift != 0,
		flags&nsEventModifierFlagControl != 0,
		flags&nsEventModifierFlagOption != 0,
		flags&nsEventModifierFlagCommand != 0,
		flags&nsEventModifierFlagCapsLock != 0,
		false, // there is no Num Lock (the flag of it means a key of the number pad, or an arrow)
		flags&nsEventModifierFlagFunction != 0,
	)
}

// backingScale returns how many pixels of the screen a point of the window
// takes: 2 on Retina
func backingScale(win objc.ID) float64 {
	if win == 0 {
		return 1
	}
	scale := objc.Send[float64](win, selBackingScaleFactor)
	if scale <= 0 {
		return 1
	}
	return scale
}

// scaledSize returns the size in points in pixels of the scale
func scaledSize(width, height int, scale float64) (int, int) {
	return max(1, int(math.Round(float64(width)*scale))), max(1, int(math.Round(float64(height)*scale)))
}

// xgViewDidChangeBackingProperties: the window moved to a screen of another
// scale, so it's painted again in its pixels
func xgViewDidChangeBackingProperties(self objc.ID, _ objc.SEL) {
	self.Send(selSetNeedsDisplay, true)
}

func eventLocationInView(self, event objc.ID) nsPoint {
	p := objc.Send[nsPoint](event, selLocationInWindow)
	return objc.Send[nsPoint](self, selConvertPointFromView, p, objc.ID(0))
}

// viewPointToInt rounds a view point to the whole point it lies in. The view
// isn't flipped and Go turns y into areaH-y, so y is rounded up: truncating
// it would move the point a whole point down after the flip.
func viewPointToInt(p nsPoint) (int, int) {
	return int(math.Floor(p.X)), int(math.Ceil(p.Y))
}

// ctrlClick is whether the left button held is a right one: Ctrl was held
// with it, which is the right button of a Mac with one
var ctrlClick bool

// otherButton is the button of otherMouseDown: 2 is the middle one, those
// after it are for the browsers
func otherButton(event objc.ID) int { return objc.Send[int](event, selButtonNumber) }

func xgHandleMouseDown(self, event objc.ID, button int) {
	win := objc.Send[objc.ID](self, selWindow)
	id := wndID(win)
	syncEventModifiers(id, event)
	emptyTextInputOf(id) // the click may move the caret
	if button == 0 && penEvent(self, event, TouchDown) {
		return
	}
	if button == 0 {
		ctrlClick = objc.Send[uint64](event, selModifierFlags)&nsEventModifierFlagControl != 0
		if ctrlClick {
			button = 1
		}
	}
	x, y := viewPointToInt(eventLocationInView(self, event))
	if n := objc.Send[int](event, selClickCount); n > 0 && n%2 == 0 { // as on Windows
		go_on_mouse_double_click(id, button, x, y)
	} else {
		go_on_mouse_down(id, button, x, y)
	}
}

func xgViewMouseDown(self objc.ID, _ objc.SEL, event objc.ID) { xgHandleMouseDown(self, event, 0) }
func xgViewRightMouseDown(self objc.ID, _ objc.SEL, event objc.ID) {
	xgHandleMouseDown(self, event, 1)
}
func xgViewOtherMouseDown(self objc.ID, _ objc.SEL, event objc.ID) {
	xgHandleMouseDown(self, event, otherButton(event))
}

func xgHandleMouseUp(self, event objc.ID, button int) {
	win := objc.Send[objc.ID](self, selWindow)
	id := wndID(win)
	syncEventModifiers(id, event)
	if button == 0 && penEvent(self, event, TouchUp) {
		return
	}
	if button == 0 && ctrlClick {
		ctrlClick, button = false, 1
	}
	x, y := viewPointToInt(eventLocationInView(self, event))
	go_on_mouse_up(id, button, x, y)
}

func xgViewMouseUp(self objc.ID, _ objc.SEL, event objc.ID)      { xgHandleMouseUp(self, event, 0) }
func xgViewRightMouseUp(self objc.ID, _ objc.SEL, event objc.ID) { xgHandleMouseUp(self, event, 1) }
func xgViewOtherMouseUp(self objc.ID, _ objc.SEL, event objc.ID) {
	xgHandleMouseUp(self, event, otherButton(event))
}

// xgViewMouseMoved: the pointer moved, with a button held or without
func xgViewMouseMoved(self objc.ID, _ objc.SEL, event objc.ID) {
	win := objc.Send[objc.ID](self, selWindow)
	id := wndID(win)
	syncEventModifiers(id, event)
	if penEvent(self, event, TouchMove) {
		return
	}
	x, y := viewPointToInt(eventLocationInView(self, event))
	go_on_mouse_move(id, x, y)
}

// A tablet's pen comes as the mouse; the event is of a subtype that tells
// the pressure too.

// penEraser: the end of the pen over the tablet is the eraser
var penEraser bool

func xgViewTabletProximity(self objc.ID, _ objc.SEL, event objc.ID) {
	const eraser = 3 // NSPointingDeviceTypeEraser
	penEraser = objc.Send[bool](event, selEntersProximity) && objc.Send[uint](event, selPointingDevice) == eraser
}

// penEvent tells of an event of a pen as of a pen; false: it is the mouse
func penEvent(self, event objc.ID, kind TouchKind) bool {
	const tabletPoint = 1 // NSEventSubtypeTabletPoint
	if objc.Send[int16](event, selEventSubtype) != tabletPoint {
		return false
	}
	win, ok := inputWindow(wndID(objc.Send[objc.ID](self, selWindow)))
	if !ok || win.onTouch == nil {
		return false
	}
	p := eventLocationInView(self, event)
	_, h := win.requestClientAreaSize()
	pressure := float64(objc.Send[float32](event, selPressure))
	win.onTouch(TouchEvent{Kind: kind, X: p.X, Y: float64(h) - p.Y, Pen: true, Eraser: penEraser,
		Contact: pressure > 0, Pressure: pressure})
	return true
}

// xgViewMagnify is two fingers moved apart on a touchpad
func xgViewMagnify(self objc.ID, _ objc.SEL, event objc.ID) {
	if w, ok := inputWindow(wndID(objc.Send[objc.ID](self, selWindow))); ok && w.onMagnify != nil {
		w.onMagnify(1 + objc.Send[float64](event, selMagnification))
	}
}

func xgViewScrollWheel(self objc.ID, _ objc.SEL, event objc.ID) {
	dx, dy, precise := scrollDelta(event)
	if dx == 0 && dy == 0 {
		return
	}
	id := wndID(objc.Send[objc.ID](self, selWindow))
	syncEventModifiers(id, event)
	// Another window may have had the pointer since
	x, y := viewPointToInt(eventLocationInView(self, event))
	go_on_mouse_move(id, x, y)
	go_on_mouse_scroll(id, dx, dy, precise)
}

// scrollDelta is how far an event of the wheel scrolls: in points from a
// touchpad (precise), in notches from a wheel
func scrollDelta(event objc.ID) (dx, dy float64, precise bool) {
	dx = objc.Send[float64](event, selScrollingDeltaX)
	dy = objc.Send[float64](event, selScrollingDeltaY)
	if precise = objc.Send[bool](event, selHasPreciseDeltas); !precise {
		dx, dy = wheelNotches(dx), wheelNotches(dy)
	}
	return dx, dy, precise
}

// wheelNotches is the notches of the wheel an event is of: the system
// tells a part of one while the wheel turns slowly and many while it turns
// fast
func wheelNotches(delta float64) float64 {
	if delta == 0 {
		return 0
	}
	return math.Copysign(max(1, min(math.Abs(delta)/3, 5)), delta)
}

func xgViewMouseEntered(self objc.ID, _ objc.SEL, _ objc.ID) {
	win := objc.Send[objc.ID](self, selWindow)
	go_on_mouse_enter(wndID(win))
}

func xgViewMouseExited(self objc.ID, _ objc.SEL, _ objc.ID) {
	win := objc.Send[objc.ID](self, selWindow)
	go_on_mouse_leave(wndID(win))
}

func xgViewUpdateTrackingAreas(self objc.ID, cmd objc.SEL) {
	self.SendSuper(cmd)

	if old, ok := cocoaTrackingAreas[self]; ok {
		self.Send(selRemoveTrackingArea, old)
		delete(cocoaTrackingAreas, self)
		old.Send(selRelease)
	}

	bounds := objc.Send[nsRect](self, selBounds)
	const opts = nsTrackingMouseEnteredAndExited | nsTrackingMouseMoved | nsTrackingActiveAlways | nsTrackingInVisibleRect
	area := objc.ID(clsNSTrackingArea).Send(selAlloc)
	area = area.Send(selInitWithRectOptionsOwnerUserInfo, bounds, opts, self, objc.ID(0))
	self.Send(selAddTrackingArea, area)
	cocoaTrackingAreas[self] = area
}

// drawRect: composites the Go-painted RGBA buffer via CoreGraphics. Buffer
// size/dest rect = drawable inside content view (not always full bounds).
// The buffer is an ordinary Go []byte, the window's own (paintBuffer),
// kept from frame to frame: newCGImageRGBA gives CoreGraphics a copy of it
// (CFDataCreate), so CoreGraphics never reads the buffer after this call.
// drawRect:'s real signature takes one NSRect struct arg; flattened to four
// float64s (unused) for the same purego.NewCallback struct-arg limitation
// noted on xgViewSetFrameSize above - the actual drawable rect is
// recomputed from contentLayoutRect/bounds instead of the dirty rect anyway.
func xgViewDrawRect(self objc.ID, _ objc.SEL, _, _, _, _ float64) {
	start := time.Now()

	win := objc.Send[objc.ID](self, selWindow)
	if win == 0 {
		return
	}
	id := wndID(win)

	drawable := drawableRectInContentView(win, self)
	width := int(math.Max(1, math.Floor(drawable.Size.Width)))
	height := int(math.Max(1, math.Floor(drawable.Size.Height)))
	// Painted in the screen's pixels (2 per point on Retina) and drawn into
	// the rect in points, so the image isn't stretched
	scale := backingScale(win)
	pixelW, pixelH := scaledSize(width, height, scale)
	stride := pixelW * 4
	dataSize := stride * pixelH

	// The window's own buffer, not a new one of tens of megabytes per frame:
	// it keeps the last frame, and the form paints over it what changed
	var buf []byte
	if w, ok := hwnds[id]; ok {
		buf = growBuffer(&w.platform.paintBuffer, dataSize)
	} else {
		buf = make([]byte, dataSize)
	}
	go_on_paint(id, unsafe.Pointer(&buf[0]), pixelW, pixelH, scale)

	ctx := objc.Send[uintptr](objc.ID(clsNSGraphicsContext).Send(selCurrentContext), selCGContext)
	colorSpace := cgColorSpaceCreateDeviceRGB()
	image := newCGImageRGBA(buf, pixelW, pixelH, colorSpace)

	bounds := objc.Send[nsRect](self, selBounds)
	dest := nsRect{
		nsPoint{math.Floor(drawable.Origin.X), math.Floor(drawable.Origin.Y)},
		nsSize{float64(width), float64(height)},
	}

	cgContextSaveGState(ctx)
	if w, ok := hwnds[id]; ok && bounds != dest { // what the picture leaves
		bg := w.platform.bgColor
		cgContextSetRGBFillColor(ctx, float64(bg.R)/255, float64(bg.G)/255, float64(bg.B)/255, 1)
		cgContextFillRect(ctx, bounds)
	}
	cgContextDrawImage(ctx, dest, image)
	cgContextRestoreGState(ctx)

	cgImageRelease(image)
	cgColorSpaceRelease(colorSpace)

	go_on_declare_draw_time(id, int(time.Since(start).Microseconds()))
}

// Files dragged from Finder: the view is a dragging destination for file URLs
// (registered in initWindow).

func xgViewDraggingEntered(self objc.ID, _ objc.SEL, sender objc.ID) uint {
	win := objc.Send[objc.ID](self, selWindow)
	if w, ok := inputWindow(wndID(win)); ok && w.onFilesDropped != nil {
		return nsDragOperationCopy
	}
	return nsDragOperationNone
}

func xgViewPerformDragOperation(self objc.ID, _ objc.SEL, sender objc.ID) bool {
	win := objc.Send[objc.ID](self, selWindow)
	pasteboard := objc.Send[objc.ID](sender, selDraggingPasteboard)
	classes := objc.ID(clsNSMutableArray).Send(selAlloc).Send(selInit)
	classes.Send(selAddObject, objc.ID(clsNSURL))
	urls := objc.Send[objc.ID](pasteboard, selReadObjectsForClassesOptions, classes, objc.ID(0))
	classes.Send(selRelease)

	var files []string
	if urls != 0 {
		n := objc.Send[int](urls, selCount)
		for i := 0; i < n; i++ {
			u := objc.Send[objc.ID](urls, selObjectAtIndex, i)
			if objc.Send[bool](u, selIsFileURL) {
				files = append(files, nsStringToGo(objc.Send[objc.ID](u, selPath)))
			}
		}
	}
	if len(files) == 0 {
		return false
	}
	p := objc.Send[nsPoint](sender, selDraggingLocation)
	p = objc.Send[nsPoint](self, selConvertPointFromView, p, objc.ID(0))
	x, y := viewPointToInt(p)
	go_on_files_dropped(wndID(win), files, x, y)
	return true
}

func registerXgClasses() {
	var err error

	xgAppDelegateClass, err = objc.RegisterClass(
		"XGAppDelegate",
		objc.GetClass("NSObject"),
		nil, nil,
		[]objc.MethodDef{
			{Cmd: selApplicationShouldTerminateAfterLastWindowClosed, Fn: xgAppShouldTerminateAfterLastWindowClosed},
			{Cmd: selApplicationShouldTerminate, Fn: xgAppShouldTerminate},
			{Cmd: selApplicationShouldHandleReopen, Fn: xgAppShouldHandleReopen},
			{Cmd: selWindowDidMove, Fn: xgWindowDidMove},
			{Cmd: selWindowShouldClose, Fn: xgWindowShouldClose},
			{Cmd: selWindowDidMiniaturize, Fn: xgWindowDidMiniaturize},
			{Cmd: selWindowShouldZoomToFrame, Fn: xgWindowShouldZoom},
			{Cmd: selWindowWillClose, Fn: xgWindowWillClose},
			{Cmd: selWindowDidResignKey, Fn: xgWindowDidResignKey},
			{Cmd: selWindowDidBecomeKey, Fn: xgWindowDidBecomeKey},
		},
	)
	if err != nil {
		panic(err)
	}

	xgPaintViewClass, err = objc.RegisterClass(
		"XGPaintView",
		objc.GetClass("NSView"),
		nil, nil,
		append([]objc.MethodDef{
			{Cmd: selAcceptsFirstResponder, Fn: xgViewAcceptsFirstResponder},
			{Cmd: selBecomeFirstResponder, Fn: xgViewBecomeFirstResponder},
			{Cmd: selIsFlipped, Fn: xgViewIsFlipped},
			{Cmd: selSetFrameSize, Fn: xgViewSetFrameSize},
			{Cmd: selKeyUp, Fn: xgViewKeyUp},
			{Cmd: selKeyDown, Fn: xgViewKeyDown},
			{Cmd: objc.RegisterName("performKeyEquivalent:"), Fn: xgViewPerformKeyEquivalent},
			{Cmd: selFlagsChanged, Fn: xgViewFlagsChanged},
			{Cmd: selMouseDown, Fn: xgViewMouseDown},
			{Cmd: selRightMouseDown, Fn: xgViewRightMouseDown},
			{Cmd: selOtherMouseDown, Fn: xgViewOtherMouseDown},
			{Cmd: selMouseUp, Fn: xgViewMouseUp},
			{Cmd: selRightMouseUp, Fn: xgViewRightMouseUp},
			{Cmd: selOtherMouseUp, Fn: xgViewOtherMouseUp},
			{Cmd: selMouseMoved, Fn: xgViewMouseMoved},
			{Cmd: selMouseDragged, Fn: xgViewMouseMoved},
			{Cmd: selRightMouseDragged, Fn: xgViewMouseMoved},
			{Cmd: selOtherMouseDragged, Fn: xgViewMouseMoved},
			{Cmd: selMagnify, Fn: xgViewMagnify},
			{Cmd: selTabletProximity, Fn: xgViewTabletProximity},
			{Cmd: selScrollWheel, Fn: xgViewScrollWheel},
			{Cmd: selMouseEntered, Fn: xgViewMouseEntered},
			{Cmd: selMouseExited, Fn: xgViewMouseExited},
			{Cmd: selUpdateTrackingAreas, Fn: xgViewUpdateTrackingAreas},
			{Cmd: selDrawRect, Fn: xgViewDrawRect},
			{Cmd: selViewDidChangeBackingProperties, Fn: xgViewDidChangeBackingProperties},
			{Cmd: selDraggingEntered, Fn: xgViewDraggingEntered},
			{Cmd: selDraggingUpdated, Fn: xgViewDraggingEntered},
			{Cmd: selPerformDragOperation, Fn: xgViewPerformDragOperation},
			{Cmd: selSourceOperationMask, Fn: xgViewSourceOperationMask},
			{Cmd: selDraggingSessionEnded, Fn: xgViewDraggingSessionEnded},
		}, append(accViewMethods(), presentViewMethods()...)...),
	)
	if err != nil {
		panic(err)
	}
	registerAccessClass()
}

/////////////////////////////////////////////////////
// Window creation and lifecycle (mirrors window.m's InitWindow/ShowWindow/
// CloseWindowById; the event loop is runLoopUntil)

// sharedAppDelegate is a single, permanent XGAppDelegate instance used only
// for NSApplicationDelegate duties (applicationShouldTerminateAfterLast
// WindowClosed:). It is set as NSApp's delegate exactly once and never
// released.
//
// window.m's original InitWindow reassigned NSApp's delegate to every new
// window's own delegate object; that was harmless there because nothing was
// ever released (a plain leak). Once xgWindowWillClose started releasing a
// closed window's delegate (see its comment), that pattern left NSApp.delegate
// - a non-retaining/weak reference - dangling at whatever window last closed:
// AppKit then segfaults the next time anything touches the app delegate,
// which happens while resuming a parent modal session after a nested child
// window closes. Using one delegate that's never released for the app-level
// role sidesteps the dangling-pointer risk entirely; each window still gets
// its own separate delegate instance for window-scoped notifications
// (windowDidMove:/windowShouldClose:/windowWillClose:), which is fine since
// nothing but that window itself ever consults its own .delegate.
var sharedAppDelegate objc.ID

// initWindow creates a new NSWindow + XGPaintView + (window-scoped)
// XGAppDelegate, mirroring window.m's InitWindow.
func initWindow() windowId {
	var wid windowId
	withAutoreleasePool(func() {
		nsApp := objc.ID(clsNSApplication).Send(selSharedApplication)
		nsApp.Send(selSetActivationPolicy, nsApplicationActivationPolicyRegular)

		if sharedAppDelegate == 0 {
			sharedAppDelegate = objc.ID(xgAppDelegateClass).Send(selAlloc).Send(selInit)
			nsApp.Send(selSetDelegate, sharedAppDelegate)
		}
		// Else a window, a dialog too, may open as a tab of another one
		objc.ID(clsNSWindow).Send(selSetAllowsAutomaticWindowTabbing, false)
		// Without a menu bar of its own (UseNativeMenuBar) the application
		// gets the application menu alone: Hide, Show All and Quit with
		// their keys (Cmd+Q) are there on every Mac application
		if mainMenu == 0 {
			setNativeMenuBar(executableName(), nil)
		}

		delegate := objc.ID(xgAppDelegateClass).Send(selAlloc).Send(selInit)

		frame := nsRect{nsPoint{100, 100}, nsSize{800, 600}}
		style := nsWindowStyleMaskTitled | nsWindowStyleMaskClosable | nsWindowStyleMaskResizable | nsWindowStyleMaskMiniaturizable

		win := objc.ID(clsNSWindow).Send(selAlloc)
		win = win.Send(selInitWithContentRectStyleMaskBackingDefer, frame, style, nsBackingStoreBuffered, false)

		view := objc.ID(xgPaintViewClass).Send(selAlloc).Send(selInitWithFrame, frame)
		presentViewCreated(view)
		win.Send(selSetContentView, view)
		view.Send(selRelease) // window now owns it via setContentView:'s internal retain

		draggedTypes := objc.ID(clsNSMutableArray).Send(selAlloc).Send(selInit)
		draggedTypes.Send(selAddObject, goStringToNS("public.file-url"))
		view.Send(selRegisterForDraggedTypes, draggedTypes)
		draggedTypes.Send(selRelease)

		win.Send(selSetTitle, goStringToNS("Window"))
		useSRGB(win)
		win.Send(selSetDelegate, delegate)
		installTextInput(win, view)

		nsApp.Send(selActivateIgnoringOtherApps, true)

		id := int(objc.Send[int](win, selWindowNumber))
		cocoaWindows[id] = win
		cocoaDelegates[id] = delegate
		wid = windowId(id)
	})
	return wid
}

// useSRGB has the window keep its picture in sRGB, which the colours of the
// library are in: else they are taken as those of the screen itself, whose
// range is wider, and come out too bright. The compositor converts it.
func useSRGB(win objc.ID) {
	space := objc.ID(objc.GetClass("NSColorSpace")).Send(objc.RegisterName("sRGBColorSpace"))
	win.Send(objc.RegisterName("setColorSpace:"), space)
}

const (
	nsEventMaskAny                = ^uint64(0)
	nsEventTypeApplicationDefined = 15
)

// appRunning is set while the outermost loop is in [NSApp run]
var appRunning bool

// runLoopUntil runs the event loop of the application, serving all the
// windows, until done is true. The outermost loop is [NSApp run]: AppKit
// does part of its work only while it runs (isRunning), e.g. it makes
// another window the key one when the key window closes. wakeEventLoop
// stops it to look at done, and it runs again if done is still false. An
// Exec called from a handler (inside run) takes the events itself, checking
// done after each one.
func runLoopUntil(done func() bool) {
	nsApp := objc.ID(clsNSApplication).Send(selSharedApplication)
	if !appRunning {
		for !done() {
			appRunning = true
			withAutoreleasePool(func() { nsApp.Send(selRun) })
			appRunning = false
		}
		return
	}
	mode := goStringToNS("kCFRunLoopDefaultMode") // NSDefaultRunLoopMode
	for !done() {
		withAutoreleasePool(func() {
			// What is posted and the timers are served inside the wait too
			until := objc.ID(clsNSDate).Send(selDistantFuture)
			ev := nsApp.Send(selNextEventMatchingMask, nsEventMaskAny, until, mode, true)
			if ev != 0 {
				nsApp.Send(selSendEvent, ev)
			}
		})
	}
}

// wakeEventLoop has runLoopUntil look at its condition again, after a
// window closed: [NSApp run] is stopped, and an event is posted, since both
// run (after stop:) and the inner loop look only after an event. It is
// deferred a turn of the loop, out of the close sequence of the window;
// during a modal session it does nothing, as stop: would end the modal loop
// instead - the modal window wakes the loop once it closes.
func wakeEventLoop() {
	dispatchAsyncMain(func() {
		nsApp := objc.ID(clsNSApplication).Send(selSharedApplication)
		if objc.Send[objc.ID](nsApp, selModalWindow) != 0 {
			return
		}
		if appRunning {
			nsApp.Send(selStop, objc.ID(0))
		}
		ev := objc.ID(clsNSEvent).Send(selOtherEventWithType, uint(nsEventTypeApplicationDefined),
			nsPoint{}, uint(0), float64(0), 0, objc.ID(0), int16(0), 0, 0)
		if ev != 0 {
			nsApp.Send(selPostEventAtStart, ev, false)
		}
	})
}

// closeWindowById closes the window at once. "close", unlike "performClose:"
// (a simulated click on the close button), does not ask windowShouldClose:,
// so a programmatic Close does not run OnClose - the same as on Windows and
// Linux. windowWillClose: is still sent, ending a modal session as usual.
func closeWindowById(id windowId) {
	if win, ok := cocoaWindows[int(id)]; ok {
		win.Send(selClose)
	}
}

func showWindow(id windowId) {
	runOnMainSync(func() {
		win, ok := cocoaWindows[int(id)]
		if !ok {
			return
		}
		if objc.Send[bool](win, selIsMiniaturized) {
			win.Send(selDeminiaturize, objc.ID(0))
		}
		win.Send(selMakeKeyAndOrderFront, objc.ID(0))
		objc.ID(clsNSApplication).Send(selSharedApplication).Send(selActivateIgnoringOtherApps, true)

		// Deferred so layout/tab bar etc. settle; fires one client-size sync to Go.
		dispatchAsyncMain(func() {
			w, ok := cocoaWindows[int(id)]
			if !ok {
				return
			}
			reportClientSizeToGo(id, w)
		})
	})
}

// showDialogWindow shows a dialog, in front and with the keyboard. Nothing
// waits for it: its parent takes no input meanwhile (see inputWindow).
func showDialogWindow(id windowId) {
	runOnMainSync(func() {
		win, ok := cocoaWindows[int(id)]
		if !ok {
			return
		}
		win.Send(selMakeKeyAndOrderFront, objc.ID(0))
		if view := objc.Send[objc.ID](win, selContentView); view != 0 && !textInputIsActive(int(id)) {
			win.Send(selMakeFirstResponder, view)
		}
		dispatchAsyncMain(func() {
			if w, ok := cocoaWindows[int(id)]; ok {
				reportClientSizeToGo(id, w)
			}
		})
	})
}

// makeWindowKey gives the keyboard to a window that is on the screen, or
// always with force, unless a panel of the system is open
func makeWindowKey(id windowId, force bool) {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return
	}
	nsApp := objc.ID(clsNSApplication).Send(selSharedApplication)
	if objc.Send[objc.ID](nsApp, selModalWindow) != 0 {
		return
	}
	if force || objc.Send[bool](win, selIsVisible) {
		win.Send(selMakeKeyAndOrderFront, objc.ID(0))
	}
}

// setDialogFrame leaves the window the close button and the size it has
func setDialogFrame(id windowId) {
	runOnMainSync(func() {
		win, ok := cocoaWindows[int(id)]
		if !ok {
			return
		}
		// It may be closed inside its own event handlers: it must outlive them
		win.Send(selSetReleasedWhenClosed, false)
		const animationNone, fullScreenAuxiliary = 2, 1 << 8
		win.Send(selSetAnimationBehavior, animationNone)
		// It may lie over a window that covers the screen
		win.Send(selSetCollectionBehavior, uint(fullScreenAuxiliary))
		mask := objc.Send[uint64](win, selStyleMask)
		mask &^= uint64(nsWindowStyleMaskMiniaturizable | nsWindowStyleMaskResizable)
		win.Send(selSetStyleMask, mask)
		for _, kind := range []int{nsWindowMiniaturizeButton, nsWindowZoomButton} {
			if btn := objc.Send[objc.ID](win, selStandardWindowButton, kind); btn != 0 {
				btn.Send(selSetHidden, true)
			}
		}
	})
}

// moveClientArea puts the top left corner of the client area at the point,
// in global top-down coordinates (the inverse of getClientOrigin)
func moveClientArea(id windowId, x, y int) {
	runOnMainSync(func() {
		win, ok := cocoaWindows[int(id)]
		if !ok {
			return
		}
		lr := objc.Send[nsRect](win, selContentLayoutRect)
		top := cocoaToTopDownY(float64(y))
		win.Send(selSetFrameOrigin, nsPoint{float64(x) - lr.Origin.X, top - lr.Origin.Y - lr.Size.Height})
	})
}

func hideWindow(id windowId) {
	runOnMainSync(func() {
		if win, ok := cocoaWindows[int(id)]; ok {
			win.Send(selOrderOut, objc.ID(0))
		}
	})
}

func updateWindow(id windowId) {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return
	}
	view := objc.Send[objc.ID](win, selContentView)
	view.Send(selSetNeedsDisplay, true)
}

/////////////////////////////////////////////////////
// Window appearance

func setWindowTitle(id windowId, title string) {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return
	}
	win.Send(selSetTitle, goStringToNS(title))
}

func setAppIconFromRGBA(pix []byte, width, height int) {
	if len(pix) == 0 || width <= 0 || height <= 0 {
		return
	}
	withAutoreleasePool(func() {
		image := newNSImageFromRGBA(pix, width, height, float64(width), float64(height))
		if image == 0 {
			return
		}
		objc.ID(clsNSApplication).Send(selSharedApplication).Send(selSetApplicationIconImage, image)
		image.Send(selRelease)
	})
}

// newNSImageFromRGBA makes an NSImage (+1 retained, the caller releases it)
// of the pixels, drawn at the size in points
func newNSImageFromRGBA(pix []byte, width, height int, pointsW, pointsH float64) objc.ID {
	colorSpaceName := goStringToNS("NSCalibratedRGBColorSpace")
	bitmapRep := objc.ID(clsNSBitmapImageRep).Send(selAlloc)
	bitmapRep = bitmapRep.Send(selInitWithBitmapDataPlanes,
		uintptr(0), width, height, 8, 4, true, false, colorSpaceName, width*4, 32)
	if bitmapRep == 0 {
		return 0
	}

	dataPtr := objc.Send[uintptr](bitmapRep, selBitmapData)
	dst := unsafe.Slice((*byte)(unsafe.Pointer(dataPtr)), width*height*4)
	copy(dst, pix)

	image := objc.ID(clsNSImage).Send(selAlloc).Send(selInitWithSize, nsSize{pointsW, pointsH})
	image.Send(selAddRepresentation, bitmapRep)
	bitmapRep.Send(selRelease)
	return image
}

// setMacCursor: cursorType mirrors native_window_darwin.go's macSetMouseCursor switch.
func setMacCursor(cursorType int) {
	var cursor objc.ID
	switch cursorType {
	case 1:
		cursor = objc.ID(clsNSCursor).Send(selArrowCursor)
	case 2:
		cursor = objc.ID(clsNSCursor).Send(selPointingHandCursor)
	case 3:
		cursor = objc.ID(clsNSCursor).Send(selResizeLeftRightCursor)
	case 4:
		cursor = objc.ID(clsNSCursor).Send(selResizeUpDownCursor)
	case 5:
		cursor = objc.ID(clsNSCursor).Send(selIBeamCursor)
	case 6:
		cursor = objc.ID(clsNSCursor).Send(selCrosshairCursor)
	case 7:
		cursor = objc.ID(clsNSCursor).Send(selOpenHandCursor)
	default:
		cursor = objc.ID(clsNSCursor).Send(selArrowCursor)
	}
	cursor.Send(selSet)
}

/////////////////////////////////////////////////////
// Window position and size

func setWindowPosition(id windowId, x, y int) {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return
	}
	frame := objc.Send[nsRect](win, selFrame)
	win.Send(selSetFrameOrigin, nsPoint{float64(x), cocoaToTopDownY(float64(y)) - frame.Size.Height})
}

// centerWindow puts the window in the middle of the screen the user works
// on, between the menu bar and the dock
func centerWindow(id windowId) {
	win, ok := cocoaWindows[int(id)]
	screen := objc.ID(clsNSScreen).Send(selMainScreen)
	if !ok || screen == 0 {
		return
	}
	size := objc.Send[nsRect](win, selFrame).Size
	area := objc.Send[nsRect](screen, selVisibleFrame)
	win.Send(selSetFrameOrigin, nsPoint{
		math.Round(area.Origin.X + (area.Size.Width-size.Width)/2),
		math.Round(max(area.Origin.Y, area.Origin.Y+(area.Size.Height-size.Height)/2)),
	})
}

func setWindowSize(id windowId, width, height int) {
	win, ok := cocoaWindows[int(id)]
	if !ok || width <= 0 || height <= 0 {
		return
	}
	win.Send(selSetContentSize, nsSize{float64(width), float64(height)})
}

// setWindowMinSize keeps the user from making the content of the window
// smaller than width x height
func setWindowMinSize(id windowId, width, height int) {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return
	}
	win.Send(selSetContentMinSize, nsSize{float64(max(width, 1)), float64(max(height, 1))})
}

func minimizeWindow(id windowId) {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return
	}
	objc.ID(clsNSApplication).Send(selSharedApplication).Send(selActivateIgnoringOtherApps, true)
	win.Send(selMakeKeyAndOrderFront, objc.ID(0))
	win.Send(selMiniaturize, objc.ID(0))
}

func maximizeWindow(id windowId) {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return
	}
	if !objc.Send[bool](win, selIsZoomed) {
		win.Send(selZoom, objc.ID(0))
	}
}

// setWindowAlwaysOnTop puts the window on the floating level (above normal windows)
func setWindowAlwaysOnTop(id windowId, onTop bool) {
	runOnMainSync(func() {
		win, ok := cocoaWindows[int(id)]
		if !ok {
			return
		}
		level := 0 // NSNormalWindowLevel
		if onTop {
			level = 3 // NSFloatingWindowLevel
		}
		win.Send(objc.RegisterName("setLevel:"), level)
	})
}

// setWindowDarkMode gives the window the dark or light (Aqua) appearance,
// which is what its title bar is drawn with.
func setWindowDarkMode(id windowId, dark bool) {
	runOnMainSync(func() {
		win, ok := cocoaWindows[int(id)]
		if !ok {
			return
		}
		name := "NSAppearanceNameAqua"
		if dark {
			name = "NSAppearanceNameDarkAqua"
		}
		withAutoreleasePool(func() {
			appearance := objc.ID(objc.GetClass("NSAppearance")).Send(objc.RegisterName("appearanceNamed:"), goStringToNS(name))
			win.Send(objc.RegisterName("setAppearance:"), appearance)
		})
	})
}

// requestUserAttention bounces the dock icon once (NSInformationalRequest)
func requestUserAttention() {
	runOnMainSync(func() {
		objc.ID(clsNSApplication).Send(selSharedApplication).Send(objc.RegisterName("requestUserAttention:"), 10)
	})
}

func systemBeep() {
	runOnMainSync(func() { nsBeepFn() })
}

// restoreWindow un-zooms a zoomed window; zoom: toggles, so it is only sent when zoomed
func restoreWindow(id windowId) {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return
	}
	if objc.Send[bool](win, selIsZoomed) {
		win.Send(selZoom, objc.ID(0))
	}
}

// isKeyWindow: the window gets the keyboard input (it is active and its
// application is in front)
func isKeyWindow(id windowId) bool {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return false
	}
	return objc.Send[bool](win, selIsKeyWindow)
}

func isWindowZoomed(id windowId) bool {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return false
	}
	return objc.Send[bool](win, selIsZoomed)
}

// setWindowAllowMinimize toggles NSWindowStyleMaskMiniaturizable, which
// governs both the miniaturize button's presence AND whether Cmd+M/the
// Window menu can miniaturize.
func setWindowAllowMinimize(id windowId, allow bool) {
	runOnMainSync(func() {
		win, ok := cocoaWindows[int(id)]
		if !ok {
			return
		}
		mask := objc.Send[uint64](win, selStyleMask)
		if allow {
			mask |= nsWindowStyleMaskMiniaturizable
		} else {
			mask &^= uint64(nsWindowStyleMaskMiniaturizable)
		}
		win.Send(selSetStyleMask, mask)
	})
}

// setWindowAllowMaximize: unlike miniaturize, AppKit ties the zoom button's
// enabled state to NSWindowStyleMaskResizable - there's no bit for "just the
// zoom button" that leaves edge-drag resizing alone - so this just hides it.
func setWindowAllowMaximize(id windowId, allow bool) {
	runOnMainSync(func() {
		win, ok := cocoaWindows[int(id)]
		if !ok {
			return
		}
		btn := objc.Send[objc.ID](win, selStandardWindowButton, nsWindowZoomButton)
		if btn != 0 {
			btn.Send(selSetHidden, !allow)
		}
	})
}

//////////////////////////////////////////////////
// Window information

func getWindowPositionX(id windowId) int {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return -1
	}
	frame := objc.Send[nsRect](win, selFrame)
	return int(frame.Origin.X)
}

func getWindowPositionY(id windowId) int {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return -1
	}
	return windowTopOriginY(win)
}

// getWindowWidth/Height: client/layout content size (same numbers as Resize
// / WM_SIZE parity on Windows).
func getWindowWidth(id windowId) int {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return -1
	}
	lr := objc.Send[nsRect](win, selContentLayoutRect)
	return int(math.Floor(lr.Size.Width))
}

func getWindowHeight(id windowId) int {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return -1
	}
	lr := objc.Send[nsRect](win, selContentLayoutRect)
	return int(math.Floor(lr.Size.Height))
}

// getClientOrigin: top-left of the client area (contentLayoutRect, the same
// rect mouse coordinates are relative to) in global top-down coordinates
// (see cocoaToTopDownY).
func getClientOrigin(id windowId) (int, int) {
	win, ok := cocoaWindows[int(id)]
	if !ok {
		return 0, 0
	}
	frame := objc.Send[nsRect](win, selFrame)
	lr := objc.Send[nsRect](win, selContentLayoutRect)
	top := frame.Origin.Y + lr.Origin.Y + lr.Size.Height
	return int(frame.Origin.X + lr.Origin.X), int(cocoaToTopDownY(top))
}

// primaryScreenHeight is the height of the screen with the menu bar
// (screens[0]): Cocoa's global coordinates have their origin at its
// bottom-left corner, on every monitor.
func primaryScreenHeight() float64 {
	screens := objc.ID(clsNSScreen).Send(selScreens)
	if objc.Send[int](screens, selCount) == 0 {
		return float64(getScreenHeight())
	}
	primary := objc.Send[objc.ID](screens, selObjectAtIndex, 0)
	return objc.Send[nsRect](primary, selFrame).Size.Height
}

// cocoaToTopDownY flips a global Cocoa Y (up from the primary screen's
// bottom) to top-down, like on Windows/X11. The same formula converts back.
func cocoaToTopDownY(y float64) float64 {
	return primaryScreenHeight() - y
}

// getScreenWorkArea: visibleFrame (without menu bar and dock) of the screen
// containing the top-down point (x, y), or of the main screen.
func getScreenWorkArea(x, y int) (int, int, int, int) {
	pt := nsPoint{float64(x), cocoaToTopDownY(float64(y))}
	screen := objc.ID(clsNSScreen).Send(selMainScreen)
	screens := objc.ID(clsNSScreen).Send(selScreens)
	for i := 0; i < objc.Send[int](screens, selCount); i++ {
		s := objc.Send[objc.ID](screens, selObjectAtIndex, i)
		f := objc.Send[nsRect](s, selFrame)
		if pt.X >= f.Origin.X && pt.X < f.Origin.X+f.Size.Width &&
			pt.Y >= f.Origin.Y && pt.Y < f.Origin.Y+f.Size.Height {
			screen = s
			break
		}
	}
	vf := objc.Send[nsRect](screen, selVisibleFrame)
	top := cocoaToTopDownY(vf.Origin.Y + vf.Size.Height)
	return int(vf.Origin.X), int(top), int(vf.Size.Width), int(vf.Size.Height)
}

// getClientAreaWidth/Height: identical to getWindowWidth/Height on Darwin.
func getClientAreaWidth(id windowId) int  { return getWindowWidth(id) }
func getClientAreaHeight(id windowId) int { return getWindowHeight(id) }

// getScreenWidth/Height: NSScreen.mainScreen frame in points (used for
// MoveToCenter in Go).
func getScreenWidth() int {
	screen := objc.ID(clsNSScreen).Send(selMainScreen)
	frame := objc.Send[nsRect](screen, selFrame)
	return int(frame.Size.Width)
}

func getScreenHeight() int {
	screen := objc.ID(clsNSScreen).Send(selMainScreen)
	frame := objc.Send[nsRect](screen, selFrame)
	return int(frame.Size.Height)
}

/////////////////////////////////////////////////////
// Timers

func startTimer(id windowId, intervalMs float64) {
	stopTimer(id)

	block := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
		stopTimer(id) // once
		go_on_timer(id)
	})
	timer := objc.ID(clsNSTimer).Send(selTimerWithTimeIntervalRepeatsBlock, intervalMs/1000.0, false, uintptr(block))
	timer.Send(selRetain) // NSTimer's own block-copy is independent of ours; so ours is released at once
	block.Release()
	// The system may join the wakeups of the timers within the tolerance,
	// which saves the battery; a frame of an animation is not to be late
	timer.Send(selSetTolerance, max(0, intervalMs-20)/1000.0/5)

	mainRunLoop := objc.ID(clsNSRunLoop).Send(selMainRunLoop)
	// Timers scheduled only in the default run loop mode pause during modal/
	// tracking loops (e.g. window dragging/resizing); common modes doesn't.
	mainRunLoop.Send(selAddTimerForMode, timer, objc.ID(commonModes))

	cocoaTimers[int(id)] = timer
}

func stopTimer(id windowId) {
	wid := int(id)
	if timer, ok := cocoaTimers[wid]; ok {
		delete(cocoaTimers, wid)
		timer.Send(selInvalidate)
		timer.Send(selRelease)
	}
}

/////////////////////////////////////////////////////
// File dialogs

func applyPanelCommonOptions(panel objc.ID, parentID windowId, title, dir string) {
	if title != "" {
		panel.Send(selSetTitle, goStringToNS(title))
	}
	if dir != "" {
		url := objc.ID(clsNSURL).Send(selFileURLWithPath, goStringToNS(dir))
		panel.Send(selSetDirectoryURL, url)
	}
	// runModal is app-modal (not attached to a specific window), but bring the
	// logical owner frontmost first so the panel doesn't appear behind it.
	if parentID >= 0 {
		if owner, ok := cocoaWindows[int(parentID)]; ok {
			owner.Send(selMakeKeyAndOrderFront, objc.ID(0))
		}
	}
	objc.ID(clsNSApplication).Send(selSharedApplication).Send(selActivateIgnoringOtherApps, true)
}

func setPanelAllowedExtensions(panel objc.ID, exts []string) {
	if len(exts) == 0 {
		return
	}
	arr := objc.ID(clsNSMutableArray).Send(selAlloc).Send(selInit)
	defer arr.Send(selRelease)
	// The types are of the system since macOS 11
	if class := objc.GetClass("UTType"); class != 0 && objc.Send[bool](panel, objc.RegisterName("respondsToSelector:"), selSetAllowedContentTypes) {
		for _, e := range exts {
			// a name like "tar.gz" is of the type of its last part
			if t := objc.ID(class).Send(selTypeWithExtension, goStringToNS(e[strings.LastIndexByte(e, '.')+1:])); t != 0 {
				arr.Send(selAddObject, t)
			}
		}
		panel.Send(selSetAllowedContentTypes, arr)
		return
	}
	for _, e := range exts {
		arr.Send(selAddObject, goStringToNS(e))
	}
	panel.Send(selSetAllowedFileTypes, arr)
}

// runPanel shows the panel and waits for it. The keys of copying and the
// rest work in its fields by the menu Edit, which the program has not
// otherwise: its own widgets know these keys themselves.
func runPanel(panel objc.ID) bool {
	edit := addEditMenu()
	ok := objc.Send[int](panel, selRunModal) == nsModalResponseOK
	if edit != 0 {
		// from its own bar: another window may have put up another meanwhile
		if bar := objc.Send[objc.ID](edit, selMenu); bar != 0 {
			bar.Send(objc.RegisterName("removeItem:"), edit)
		}
	}
	// a window closed meanwhile did not wake the loop while the panel was
	// modal: Exec waiting for it looks again
	wakeEventLoop()
	return ok
}

func showOpenFileDialog(parentID windowId, title, dir string, exts []string, allowMultiple bool) []string {
	var result []string
	runOnMainSync(func() {
		withAutoreleasePool(func() {
			panel := objc.ID(clsNSOpenPanel).Send(selOpenPanel)
			panel.Send(selSetCanChooseFiles, true)
			panel.Send(selSetCanChooseDirectories, false)
			panel.Send(selSetAllowsMultipleSelection, allowMultiple)
			applyPanelCommonOptions(panel, parentID, title, dir)
			setPanelAllowedExtensions(panel, exts)

			if runPanel(panel) {
				urls := objc.Send[objc.ID](panel, selURLs)
				count := objc.Send[int](urls, selCount)
				for i := 0; i < count; i++ {
					u := objc.Send[objc.ID](urls, selObjectAtIndex, i)
					p := objc.Send[objc.ID](u, selPath)
					result = append(result, nsStringToGo(p))
				}
			}
		})
	})
	return result
}

func showSaveFileDialog(parentID windowId, title, dir, defaultName string, exts []string) string {
	var result string
	runOnMainSync(func() {
		withAutoreleasePool(func() {
			panel := objc.ID(clsNSSavePanel).Send(selSavePanel)
			panel.Send(selSetCanCreateDirectories, true)
			applyPanelCommonOptions(panel, parentID, title, dir)
			if defaultName != "" {
				panel.Send(selSetNameFieldStringValue, goStringToNS(defaultName))
			}
			setPanelAllowedExtensions(panel, exts)

			if runPanel(panel) {
				u := objc.Send[objc.ID](panel, selURL)
				p := objc.Send[objc.ID](u, selPath)
				result = nsStringToGo(p)
			}
		})
	})
	return result
}

func showSelectDirectoryDialog(parentID windowId, title, dir string) string {
	var result string
	runOnMainSync(func() {
		withAutoreleasePool(func() {
			panel := objc.ID(clsNSOpenPanel).Send(selOpenPanel)
			panel.Send(selSetCanChooseFiles, false)
			panel.Send(selSetCanChooseDirectories, true)
			panel.Send(selSetCanCreateDirectories, true)
			panel.Send(selSetAllowsMultipleSelection, false)
			applyPanelCommonOptions(panel, parentID, title, dir)

			if runPanel(panel) {
				u := objc.Send[objc.ID](panel, selURL)
				p := objc.Send[objc.ID](u, selPath)
				result = nsStringToGo(p)
			}
		})
	})
	return result
}
