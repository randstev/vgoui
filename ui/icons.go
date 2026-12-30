package ui

import (
	"image"
	"image/color"
	"math"
)

// Icon is one of the library's small line icons, drawn at any scale
type Icon uint8

const (
	IconNone Icon = iota
	IconAdd
	IconRemove
	IconClose
	IconCheck
	IconSearch
	IconFile
	IconFolder
	IconSave
	IconUndo
	IconRedo
	IconUp
	IconDown
	IconLeft
	IconRight
	IconMenu
	IconRefresh
	IconCopy
	IconTrash
	IconEdit
	IconInfo
	IconWarning
	IconPen
	IconEraser
	IconBucket
	IconDropper
	IconSelect
	IconHand
	IconLine
	IconRect
	IconEllipse
	IconText
	IconZoomIn
	IconZoomOut
	IconZoomFit
	IconImage
	IconPlay
	IconPause
	IconStop
	IconSettings
	IconHome
	IconEye
	IconEyeOff
	IconLock
	IconUnlock
	IconGrid
	IconStar
	IconDownload
	IconUpload
	IconPrint
	IconBell
	IconCalendar
	IconUser
	IconLink
	IconList
	IconSun
	IconMoon
	IconPolyline
	IconArc
	IconRuler
	IconMove
	IconRotate
	IconLayers
	IconSend    // a paper plane
	IconAttach  // a paper clip
	IconSmile   // a face: emoji
	IconReply   // an arrow back
	IconForward // an arrow on
	IconPin     // a pin
	IconMic     // a microphone
	IconPhone   // a handset
	IconVideo   // a camera
	IconMore    // three dots in a row
	IconMoreV   // three dots in a column
	IconChecks  // two checks: read
	IconArchive // a box
	IconBellOff // no sounds
	IconMessage // a speech bubble

	// mail and formatted text
	IconInbox     // a tray
	IconMail      // an envelope
	IconTag       // a label
	IconReplyAll  // two arrows back
	IconBold      // B: the formats of a text
	IconItalic    // I
	IconUnderline // U
	IconStrike    // S struck
	IconNumbers   // a numbered list
	IconQuote     // a quote
	IconFilter    // a funnel
	iconCount
)

// IconButton is a square button showing an icon; tip is its tooltip (and
// its id). True when it was clicked.
func (c *Ctx) IconButton(icon Icon, tip string) bool {
	i := c.add(kIconButton, tip, fHover|fFocus)
	n := &c.rec.nodes[i]
	n.ival = int(icon)
	nid := n.id
	if tip != "" {
		c.Tooltip(tip)
	}
	hit := c.clicked == nid || c.activated(nid)
	if hit {
		c.changed = true // what the program does with it is shown at once
	}
	return hit
}

// Icon draws an icon in the box of size x size with the top-left corner
// (x, y)
func (p *Painter) Icon(icon Icon, x, y, size float64, col color.NRGBA) {
	b := p.box(rectF{x, y, x + size, y + size})
	iconLines(p, icon, b.x0, b.y0, (b.x1-b.x0)/16, col)
}

// drawIcon draws the icon in the box r with lines of the colour
func drawIcon(p *painter, icon Icon, r image.Rectangle, col color.NRGBA) {
	defer p.rtlIcon(icon, r)() // rtl.go
	s := float64(min(r.Dx(), r.Dy())) / 16
	iconLines(p, icon, float64(r.Min.X)+(float64(r.Dx())-16*s)/2, float64(r.Min.Y)+(float64(r.Dy())-16*s)/2, s, col)
}

// iconLines draws the icon on a 16 x 16 grid with squares of the size s
func iconLines(p interface{ add(item) }, icon Icon, ox, oy, s float64, col color.NRGBA) {
	w := math.Max(1.25, 1.5*s)
	L := func(x0, y0, x1, y1 float64) {
		p.add(item{op: opLine, r: rectF{ox + x0*s, oy + y0*s, ox + x1*s, oy + y1*s}, w: w, col: col})
	}
	R := func(x0, y0, x1, y1, rad float64) {
		p.add(item{op: opStroke, r: rectF{ox + x0*s, oy + y0*s, ox + x1*s, oy + y1*s}, rad: rad * s, w: w, col: col})
	}
	C := func(cx, cy, rad float64) { R(cx-rad, cy-rad, cx+rad, cy+rad, rad) }
	Dot := func(cx, cy float64) {
		d := w * 0.75
		p.add(item{op: opFill, r: rectF{ox + cx*s - d, oy + cy*s - d, ox + cx*s + d, oy + cy*s + d}, rad: d, col: col})
	}
	arc := func(cx, cy, rad, a0, a1 float64) { // a polyline along a circle, angles in degrees
		n := 10
		px, py := cx+rad*math.Cos(a0*math.Pi/180), cy+rad*math.Sin(a0*math.Pi/180)
		for k := 1; k <= n; k++ {
			a := (a0 + (a1-a0)*float64(k)/float64(n)) * math.Pi / 180
			x, y := cx+rad*math.Cos(a), cy+rad*math.Sin(a)
			L(px, py, x, y)
			px, py = x, y
		}
	}
	switch icon {
	case IconAdd:
		L(8, 3, 8, 13)
		L(3, 8, 13, 8)
	case IconRemove:
		L(3, 8, 13, 8)
	case IconClose:
		L(4, 4, 12, 12)
		L(12, 4, 4, 12)
	case IconCheck:
		L(3, 8.5, 6.5, 12)
		L(6.5, 12, 13, 4.5)
	case IconSearch:
		C(7, 7, 4)
		L(10, 10, 13.5, 13.5)
	case IconFile:
		L(4, 2, 9.5, 2)
		L(9.5, 2, 12, 4.5)
		L(12, 4.5, 12, 14)
		L(12, 14, 4, 14)
		L(4, 14, 4, 2)
		L(9.5, 2, 9.5, 4.5)
		L(9.5, 4.5, 12, 4.5)
	case IconFolder:
		L(2, 4, 6, 4)
		L(6, 4, 7.5, 5.5)
		L(7.5, 5.5, 14, 5.5)
		L(14, 5.5, 14, 13)
		L(14, 13, 2, 13)
		L(2, 13, 2, 4)
	case IconSave:
		R(2.5, 2.5, 13.5, 13.5, 1.5)
		L(5, 2.5, 5, 6)
		L(5, 6, 10.5, 6)
		L(10.5, 6, 10.5, 2.5)
		L(5, 13.5, 5, 9.5)
		L(5, 9.5, 11, 9.5)
		L(11, 9.5, 11, 13.5)
	case IconUndo:
		arc(9, 9.5, 4.5, -90, 90)
		L(9, 14, 5, 14)
		L(9, 5, 3, 5)
		L(3, 5, 5.5, 2.5)
		L(3, 5, 5.5, 7.5)
	case IconRedo:
		arc(7, 9.5, 4.5, 90, 270)
		L(7, 14, 11, 14)
		L(7, 5, 13, 5)
		L(13, 5, 10.5, 2.5)
		L(13, 5, 10.5, 7.5)
	case IconUp:
		L(4, 10, 8, 6)
		L(8, 6, 12, 10)
	case IconDown:
		L(4, 6, 8, 10)
		L(8, 10, 12, 6)
	case IconLeft:
		L(10, 4, 6, 8)
		L(6, 8, 10, 12)
	case IconRight:
		L(6, 4, 10, 8)
		L(10, 8, 6, 12)
	case IconMenu:
		L(3, 4.5, 13, 4.5)
		L(3, 8, 13, 8)
		L(3, 11.5, 13, 11.5)
	case IconRefresh:
		arc(8, 8, 5, -60, 230)
		L(10.5, 3.7, 13.5, 3.2)
		L(10.5, 3.7, 11.2, 6.6)
	case IconCopy:
		R(5.5, 5.5, 13.5, 13.5, 1.5)
		L(3, 10.5, 2.5, 10.5)
		L(2.5, 10.5, 2.5, 2.5)
		L(2.5, 2.5, 10.5, 2.5)
		L(10.5, 2.5, 10.5, 3)
	case IconTrash:
		L(2.5, 4, 13.5, 4)
		L(6, 4, 6, 2.5)
		L(6, 2.5, 10, 2.5)
		L(10, 2.5, 10, 4)
		L(4, 4, 5, 14)
		L(5, 14, 11, 14)
		L(11, 14, 12, 4)
		L(7, 7, 7, 11)
		L(9, 7, 9, 11)
	case IconEdit:
		L(3, 13, 3.5, 10)
		L(3.5, 10, 10.5, 3)
		L(10.5, 3, 13, 5.5)
		L(13, 5.5, 6, 12.5)
		L(6, 12.5, 3, 13)
		L(9, 4.5, 11.5, 7)
	case IconInfo:
		C(8, 8, 6)
		L(8, 7.5, 8, 11)
		Dot(8, 5)
	case IconWarning:
		L(8, 2, 14.5, 13.5)
		L(14.5, 13.5, 1.5, 13.5)
		L(1.5, 13.5, 8, 2)
		L(8, 6, 8, 9.5)
		Dot(8, 11.5)
	case IconPen:
		L(3, 13, 4.5, 9)
		L(4.5, 9, 11, 2.5)
		L(11, 2.5, 13.5, 5)
		L(13.5, 5, 7, 11.5)
		L(7, 11.5, 3, 13)
	case IconEraser:
		L(2.5, 10, 9, 3)
		L(9, 3, 13.5, 7)
		L(13.5, 7, 7.5, 13)
		L(7.5, 13, 5, 13)
		L(5, 13, 2.5, 10)
		L(5.8, 6.5, 10.3, 10.3)
		L(7.5, 13.5, 13.5, 13.5)
	case IconBucket:
		L(7, 2, 13, 8)
		L(13, 8, 7.5, 13.5)
		L(7.5, 13.5, 1.5, 8)
		L(1.5, 8, 7, 2)
		L(1.5, 8, 13, 8)
		L(14, 10, 14, 12.5)
		Dot(14, 12.5)
	case IconDropper:
		L(2.5, 13.5, 3.5, 10.5)
		L(3.5, 10.5, 9, 5)
		L(9, 5, 11, 7)
		L(11, 7, 5.5, 12.5)
		L(5.5, 12.5, 2.5, 13.5)
		L(8, 4, 12, 8)
		L(10, 6, 13, 3)
	case IconSelect:
		for k := 0.0; k < 3; k++ {
			L(3+k*4, 3, 5+k*4, 3)
			L(3+k*4, 13, 5+k*4, 13)
			L(3, 3+k*4, 3, 5+k*4)
			L(13, 3+k*4, 13, 5+k*4)
		}
	case IconHand:
		L(5, 9, 5, 4)
		L(7, 7.5, 7, 2.5)
		L(9, 7.5, 9, 2.5)
		L(11, 8, 11, 3.5)
		L(13, 9, 13, 6)
		L(5, 9, 3, 8)
		L(3, 8, 5.5, 12.5)
		L(5.5, 12.5, 7, 13.5)
		L(7, 13.5, 11, 13.5)
		L(11, 13.5, 13, 11)
		L(13, 11, 13, 9)
	case IconLine:
		L(3, 13, 13, 3)
	case IconPolyline:
		L(2, 12, 6, 4)
		L(6, 4, 10, 11)
		L(10, 11, 14, 4)
	case IconArc:
		arc(3, 13, 10, -90, 0)
	case IconRect:
		R(2.5, 3.5, 13.5, 12.5, 0)
	case IconEllipse:
		C(8, 8, 5.5)
	case IconText:
		L(3, 3, 13, 3)
		L(3, 3, 3, 5)
		L(13, 3, 13, 5)
		L(8, 3, 8, 13.5)
		L(6, 13.5, 10, 13.5)
	case IconZoomIn:
		C(7, 7, 4.5)
		L(10.3, 10.3, 14, 14)
		L(7, 5, 7, 9)
		L(5, 7, 9, 7)
	case IconZoomOut:
		C(7, 7, 4.5)
		L(10.3, 10.3, 14, 14)
		L(5, 7, 9, 7)
	case IconZoomFit:
		L(2, 5, 2, 2)
		L(2, 2, 5, 2)
		L(11, 2, 14, 2)
		L(14, 2, 14, 5)
		L(14, 11, 14, 14)
		L(14, 14, 11, 14)
		L(5, 14, 2, 14)
		L(2, 14, 2, 11)
		R(5, 5, 11, 11, 0)
	case IconImage:
		R(2, 3, 14, 13, 1)
		L(2.5, 12, 6, 8)
		L(6, 8, 9, 11)
		L(9, 11, 11, 9)
		L(11, 9, 13.5, 12)
		Dot(10.5, 6)
	case IconPlay:
		L(4, 2.5, 13, 8)
		L(13, 8, 4, 13.5)
		L(4, 13.5, 4, 2.5)
	case IconPause:
		L(5.5, 3, 5.5, 13)
		L(10.5, 3, 10.5, 13)
	case IconStop:
		R(3.5, 3.5, 12.5, 12.5, 1)
	case IconSettings:
		C(8, 8, 2.2)
		C(8, 8, 4.8)
		for k := range 8 {
			a := float64(k) * math.Pi / 4
			L(8+4.8*math.Cos(a), 8+4.8*math.Sin(a), 8+6.6*math.Cos(a), 8+6.6*math.Sin(a))
		}
	case IconHome:
		L(2, 8, 8, 2.5)
		L(8, 2.5, 14, 8)
		L(3.5, 7, 3.5, 13.5)
		L(3.5, 13.5, 12.5, 13.5)
		L(12.5, 13.5, 12.5, 7)
	case IconEye, IconEyeOff:
		arc(8, 12.2, 7.2, -145, -35)
		arc(8, 3.8, 7.2, 35, 145)
		C(8, 8, 2)
		if icon == IconEyeOff {
			L(3, 13, 13, 3)
		}
	case IconLock, IconUnlock:
		R(3.5, 7, 12.5, 13.5, 1)
		arc(8, 5.5, 2.5, 180, 360)
		L(5.5, 5.5, 5.5, 7)
		if icon == IconLock {
			L(10.5, 5.5, 10.5, 7)
		}
	case IconGrid:
		for k := 0.0; k < 3; k++ {
			L(2.5, 4+k*4, 13.5, 4+k*4)
			L(4+k*4, 2.5, 4+k*4, 13.5)
		}
	case IconStar:
		px, py := 8.0, 1.5
		for k := 1; k <= 10; k++ {
			rad := 6.5
			if k%2 == 1 {
				rad = 2.8
			}
			s, co := math.Sincos(float64(k)*math.Pi/5 - math.Pi/2)
			x, y := 8+rad*co, 8+rad*s
			L(px, py, x, y)
			px, py = x, y
		}
	case IconDownload, IconUpload:
		L(8, 2.5, 8, 10)
		if icon == IconDownload {
			L(5, 7, 8, 10)
			L(8, 10, 11, 7)
		} else {
			L(5, 5.5, 8, 2.5)
			L(8, 2.5, 11, 5.5)
		}
		L(2.5, 10.5, 2.5, 13.5)
		L(2.5, 13.5, 13.5, 13.5)
		L(13.5, 13.5, 13.5, 10.5)
	case IconPrint:
		R(2.5, 6, 13.5, 11, 1)
		L(4.5, 6, 4.5, 2.5)
		L(4.5, 2.5, 11.5, 2.5)
		L(11.5, 2.5, 11.5, 6)
		L(4.5, 9, 4.5, 13.5)
		L(4.5, 13.5, 11.5, 13.5)
		L(11.5, 13.5, 11.5, 9)
	case IconBell:
		arc(8, 6.5, 4, 180, 360)
		L(4, 6.5, 4, 10)
		L(12, 6.5, 12, 10)
		L(4, 10, 2.5, 12)
		L(2.5, 12, 13.5, 12)
		L(13.5, 12, 12, 10)
		Dot(8, 14)
	case IconCalendar:
		R(2.5, 3.5, 13.5, 13.5, 1)
		L(2.5, 6.5, 13.5, 6.5)
		L(5.5, 2, 5.5, 4.5)
		L(10.5, 2, 10.5, 4.5)
		Dot(5.5, 9.5)
		Dot(8, 9.5)
		Dot(10.5, 9.5)
	case IconUser:
		C(8, 5, 2.8)
		arc(8, 14, 5.5, 180, 360)
	case IconLink:
		R(1.5, 5.5, 8, 10.5, 2.5)
		R(8, 5.5, 14.5, 10.5, 2.5)
		L(5.5, 8, 10.5, 8)
	case IconList:
		for k := 0.0; k < 3; k++ {
			Dot(3, 4+k*4)
			L(6, 4+k*4, 13.5, 4+k*4)
		}
	case IconSun:
		C(8, 8, 3)
		for k := range 8 {
			a := float64(k) * math.Pi / 4
			L(8+4.8*math.Cos(a), 8+4.8*math.Sin(a), 8+6.3*math.Cos(a), 8+6.3*math.Sin(a))
		}
	case IconMoon:
		arc(8, 8, 6, 60, 300)
		arc(13, 8, 5.2, 110, 250)
	case IconRuler:
		R(1.5, 5, 14.5, 11, 0)
		for k := 0.0; k < 4; k++ {
			L(4+k*2.7, 5, 4+k*2.7, 8)
		}
	case IconMove:
		L(8, 1.5, 8, 14.5)
		L(1.5, 8, 14.5, 8)
		L(6, 3.5, 8, 1.5)
		L(8, 1.5, 10, 3.5)
		L(6, 12.5, 8, 14.5)
		L(8, 14.5, 10, 12.5)
		L(3.5, 6, 1.5, 8)
		L(1.5, 8, 3.5, 10)
		L(12.5, 6, 14.5, 8)
		L(14.5, 8, 12.5, 10)
	case IconRotate:
		arc(8, 8, 5.5, -30, 240)
		L(13, 5, 13.2, 1.8)
		L(13, 5, 9.8, 4.8)
	case IconLayers:
		L(8, 2, 14, 5.5)
		L(14, 5.5, 8, 9)
		L(8, 9, 2, 5.5)
		L(2, 5.5, 8, 2)
		L(2, 8.5, 8, 12)
		L(8, 12, 14, 8.5)
		L(2, 11, 8, 14.5)
		L(8, 14.5, 14, 11)

	case IconSend:
		L(2, 2.5, 14, 8)
		L(14, 8, 2, 13.5)
		L(2, 13.5, 4.5, 8)
		L(4.5, 8, 2, 2.5)
		L(4.5, 8, 9, 8)
	case IconAttach:
		L(11, 4.5, 11, 10.5)
		arc(8.5, 10.5, 2.5, 0, 180)
		L(6, 10.5, 6, 3.5)
		arc(7.75, 3.5, 1.75, 180, 360)
		L(9.5, 3.5, 9.5, 10)
	case IconSmile:
		C(8, 8, 6)
		Dot(6, 6.5)
		Dot(10, 6.5)
		arc(8, 8.5, 3, 20, 160)
	case IconReply:
		L(2.5, 7, 6.5, 3)
		L(2.5, 7, 6.5, 11)
		L(2.5, 7, 9.5, 7)
		arc(9.5, 10.5, 3.5, -90, 90)
	case IconForward:
		L(13.5, 7, 9.5, 3)
		L(13.5, 7, 9.5, 11)
		L(13.5, 7, 6.5, 7)
		arc(6.5, 10.5, 3.5, 270, 90)
	case IconPin:
		L(6, 2, 10, 2)
		L(6.5, 2, 6.5, 7)
		L(9.5, 2, 9.5, 7)
		L(6.5, 7, 4, 9.5)
		L(9.5, 7, 12, 9.5)
		L(4, 9.5, 12, 9.5)
		L(8, 9.5, 8, 14.5)
	case IconMic:
		R(6, 1.5, 10, 9.5, 2)
		arc(8, 7.5, 4.5, 0, 180)
		L(8, 12, 8, 14.5)
		L(5.5, 14.5, 10.5, 14.5)
	case IconPhone:
		L(3, 3.5, 5.5, 2.5)
		L(5.5, 2.5, 7, 5.5)
		L(7, 5.5, 5.5, 7)
		L(5.5, 7, 9, 10.5)
		L(9, 10.5, 10.5, 9)
		L(10.5, 9, 13.5, 10.5)
		L(13.5, 10.5, 12.5, 13)
		arc(12.5, 3.5, 9.5, 90, 180)
	case IconVideo:
		R(1.5, 4, 10.5, 12, 1.5)
		L(10.5, 7, 14.5, 4.5)
		L(14.5, 4.5, 14.5, 11.5)
		L(14.5, 11.5, 10.5, 9)
	case IconMore:
		Dot(3.5, 8)
		Dot(8, 8)
		Dot(12.5, 8)
	case IconMoreV:
		Dot(8, 3.5)
		Dot(8, 8)
		Dot(8, 12.5)
	case IconChecks:
		L(1, 8.5, 4, 11.5)
		L(4, 11.5, 10, 4.5)
		L(7.5, 11.5, 14.5, 4.5)
		L(6.5, 10.5, 7.5, 11.5)
	case IconArchive:
		R(1.5, 2.5, 14.5, 5.5, 0.5)
		L(2.5, 5.5, 2.5, 13.5)
		L(13.5, 5.5, 13.5, 13.5)
		L(2.5, 13.5, 13.5, 13.5)
		L(6, 8.5, 10, 8.5)
	case IconBellOff:
		arc(8, 6.5, 4, 180, 360)
		L(4, 6.5, 4, 10)
		L(12, 6.5, 12, 10)
		L(4, 10, 2.5, 12)
		L(2.5, 12, 13.5, 12)
		L(13.5, 12, 12, 10)
		Dot(8, 14)
		L(2, 2, 14, 14)
	case IconMessage:
		R(1.5, 2.5, 14.5, 11, 2.5)
		L(4.5, 11, 3.5, 14)
		L(3.5, 14, 7.5, 11)
	default:
		iconLinesMore(icon, L, R, Dot, arc)
	}
}
