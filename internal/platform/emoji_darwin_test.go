package platform

import (
	"image/color"
	"testing"
)

func TestEmoji(t *testing.T) {
	emojiMu.Lock()
	defer emojiMu.Unlock()
	if !colorEmoji() {
		t.Fatal("no emoji in colour")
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
		if p[0] > 200 && p[1] > 140 && p[2] < 120 {
			colored++
		}
	}
	if colored < 100 {
		t.Fatalf("%d yellow pixels", colored)
	}
	for _, s := range []string{"☀️", "😀", "👨‍👩‍👧", "🇫🇷", "👍🏽", "1️⃣"} {
		p := drawEmojiPic(s, 16, color.NRGBA{A: 255})
		if p.pix == nil || p.adv == 0 || p.adv > 30 {
			t.Errorf("%s: %d wide", s, p.adv)
		}
	}
	for _, s := range []string{"a", "世", "\U000E0FFF"} {
		if p := drawEmojiPic(s, 16, color.NRGBA{A: 255}); p.pix != nil || p.adv != 0 {
			t.Errorf("%q is not of the font", s)
		}
	}
}
