//go:build !linux && !darwin && (!windows || arm64)

package platform

import "image/color"

func colorEmoji() bool { return false }

func drawEmojiPic(string, float64, color.NRGBA) *emojiPic { return &emojiPic{} }
