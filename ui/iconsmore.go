package ui

// iconLinesMore draws the icons of mail and of formatted text
func iconLinesMore(icon Icon, L func(x0, y0, x1, y1 float64), R func(x0, y0, x1, y1, rad float64),
	Dot func(cx, cy float64), arc func(cx, cy, rad, a0, a1 float64)) {
	switch icon {
	case IconInbox:
		R(1.5, 2.5, 14.5, 13.5, 1.5)
		L(1.5, 9, 5, 9)
		L(5, 9, 6, 11)
		L(6, 11, 10, 11)
		L(10, 11, 11, 9)
		L(11, 9, 14.5, 9)
	case IconMail:
		R(1.5, 3.5, 14.5, 12.5, 1.5)
		L(2, 4.5, 8, 9)
		L(8, 9, 14, 4.5)
	case IconTag:
		L(2, 2, 8.5, 2)
		L(8.5, 2, 14, 7.5)
		L(14, 7.5, 7.5, 14)
		L(7.5, 14, 2, 8.5)
		L(2, 8.5, 2, 2)
		Dot(5.2, 5.2)
	case IconReplyAll:
		L(5.5, 7, 9, 3.5)
		L(5.5, 7, 9, 10.5)
		L(1.5, 7, 5, 3.5)
		L(1.5, 7, 5, 10.5)
		L(5.5, 7, 10.5, 7)
		arc(10.5, 10.5, 3.5, -90, 90)
	case IconBold:
		L(4.5, 2.5, 4.5, 13.5)
		L(4.5, 2.5, 8.5, 2.5)
		arc(8.5, 5.25, 2.75, -90, 90)
		L(4.5, 8, 9, 8)
		arc(9, 10.75, 2.75, -90, 90)
		L(4.5, 13.5, 9, 13.5)
	case IconItalic:
		L(7, 2.5, 12, 2.5)
		L(4, 13.5, 9, 13.5)
		L(9.5, 2.5, 6.5, 13.5)
	case IconUnderline:
		L(4.5, 2, 4.5, 7.5)
		L(11.5, 2, 11.5, 7.5)
		arc(8, 7.5, 3.5, 0, 180)
		L(3, 14, 13, 14)
	case IconStrike:
		arc(8, 5, 3, -20, -270)
		arc(8, 11, 3, 160, -90)
		L(2.5, 8, 13.5, 8)
	case IconNumbers:
		L(3, 2.5, 3, 6)
		L(2, 3.5, 3, 2.5)
		L(2, 9.5, 4, 9.5)
		L(4, 9.5, 2, 13)
		L(2, 13, 4.5, 13)
		for k := 0.0; k < 3; k++ {
			L(7, 3.5+k*4.5, 14, 3.5+k*4.5)
		}
	case IconQuote:
		L(3, 2.5, 3, 13.5)
		L(6.5, 4.5, 14, 4.5)
		L(6.5, 8, 14, 8)
		L(6.5, 11.5, 11, 11.5)
	case IconFilter:
		L(1.5, 3, 14.5, 3)
		L(1.5, 3, 6.5, 8.5)
		L(14.5, 3, 9.5, 8.5)
		L(6.5, 8.5, 6.5, 14)
		L(9.5, 8.5, 9.5, 12.5)
		L(6.5, 14, 9.5, 12.5)
	}
}
