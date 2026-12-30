package platform

import (
	"image/color"
	"testing"
)

func TestEmoji(t *testing.T) {
	emojiMu.Lock()
	defer emojiMu.Unlock()
	if !colorEmoji() {
		t.Skip("no emoji font in colour here")
	}
	one := drawEmojiPic("👍", 28, color.NRGBA{A: 255})
	if one.pix == nil || one.adv < 20 || one.adv > 60 {
		t.Fatalf("a thumb: %+v", one)
	}
	colored := 0
	for i := 0; i < len(one.pix.Pix); i += 4 {
		p := one.pix.Pix[i : i+4]
		if p[0] > p[3] || p[1] > p[3] || p[2] > p[3] {
			t.Fatal("not premultiplied", p)
		}
		if p[0] > 200 && p[1] > 140 && p[2] < 100 {
			colored++
		}
	}
	if colored < 100 {
		t.Fatalf("%d yellow pixels", colored)
	}
	for _, s := range []string{"☀️", "😀"} {
		if p := drawEmojiPic(s, 16, color.NRGBA{A: 255}); p.pix == nil || p.adv == 0 {
			t.Errorf("no %s", s)
		}
	}
	if p := drawEmojiPic("\U000E0FFF", 16, color.NRGBA{A: 255}); p.pix != nil || p.adv != 0 {
		t.Error("what the font lacks is drawn")
	}
	if emojiFont.hbFont == nil {
		t.Skip("no HarfBuzz here")
	}
	// one picture each
	for _, s := range []string{"👨‍👩‍👧", "🇫🇷", "👍🏿", "1️⃣", "🏳️‍🌈"} {
		if p := drawEmojiPic(s, 28, color.NRGBA{A: 255}); p.pix == nil || p.adv > one.adv*3/2 {
			t.Errorf("%s is %d wide, not %d", s, p.adv, one.adv)
		}
	}
	// without HarfBuzz the first character is drawn
	old := emojiFont.hbFont
	emojiFont.hbFont = nil
	defer func() { emojiFont.hbFont = old }()
	if p := drawEmojiPic("👨‍👩‍👧", 28, color.NRGBA{A: 255}); p.pix == nil || p.adv != one.adv {
		t.Errorf("%d wide without HarfBuzz, not %d", p.adv, one.adv)
	}
}

func BenchmarkEmoji(b *testing.B) {
	emojiMu.Lock()
	defer emojiMu.Unlock()
	if !colorEmoji() {
		b.Skip("no emoji font in colour here")
	}
	for b.Loop() {
		drawEmojiPic("👍", 18, color.NRGBA{A: 255})
	}
}
