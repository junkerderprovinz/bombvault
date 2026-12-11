package bootdrill

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"image"
	"image/color"
	"image/png"
)

// frame is one picture of the screen.
type frame struct {
	sum   [sha256.Size]byte
	png   []byte
	blank bool
}

// blankShare is the share of pixels that may differ from the first one on a
// screen that shows nothing: a cursor, a stray dot.
const blankShare = 1000

func decodeFrame(raw []byte) (frame, error) {
	var (
		img image.Image
		err error
	)
	switch {
	case bytes.HasPrefix(raw, []byte("P6")):
		img, err = decodePPM(raw)
	case bytes.HasPrefix(raw, []byte("\x89PNG")):
		img, err = png.Decode(bytes.NewReader(raw))
	default:
		err = errors.New("the picture of the screen is neither PPM nor PNG")
	}
	if err != nil {
		return frame{}, err
	}
	rgba, ok := img.(*image.RGBA)
	if !ok {
		b := img.Bounds()
		rgba = image.NewRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				rgba.Set(x, y, img.At(x, y))
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, rgba); err != nil {
		return frame{}, err
	}
	return frame{sum: sha256.Sum256(rgba.Pix), png: buf.Bytes(), blank: blank(rgba)}, nil
}

func blank(img *image.RGBA) bool {
	if len(img.Pix) < 4 {
		return true
	}
	first := img.Pix[:4]
	allowed := len(img.Pix) / 4 / blankShare
	for i := 0; i+3 < len(img.Pix); i += 4 {
		if !near(img.Pix[i:i+3], first) {
			if allowed--; allowed < 0 {
				return false
			}
		}
	}
	return true
}

func near(a, b []byte) bool {
	for i := range 3 {
		d := int(a[i]) - int(b[i])
		if d < -16 || d > 16 {
			return false
		}
	}
	return true
}

// decodePPM reads a binary PPM, which QEMU's screendump writes.
func decodePPM(raw []byte) (image.Image, error) {
	var head [4]int
	pos := 2
	for i := 1; i < len(head); i++ {
		for pos < len(raw) && (isSpace(raw[pos]) || raw[pos] == '#') {
			if raw[pos] == '#' {
				for pos < len(raw) && raw[pos] != '\n' {
					pos++
				}
				continue
			}
			pos++
		}
		start := pos
		for pos < len(raw) && raw[pos] >= '0' && raw[pos] <= '9' && pos-start < 6 {
			head[i] = head[i]*10 + int(raw[pos]-'0')
			pos++
		}
		if pos == start || pos >= len(raw) || !isSpace(raw[pos]) {
			return nil, errors.New("the PPM header does not read")
		}
	}
	w, h, maxval := head[1], head[2], head[3]
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 || maxval <= 0 || maxval > 255 {
		return nil, errors.New("the PPM header is not one of a screen")
	}
	px := raw[pos+1:]
	if len(px) < w*h*3 {
		return nil, errors.New("the PPM holds fewer pixels than its header says")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range w * h {
		img.SetRGBA(i%w, i/w, color.RGBA{R: scale(px[i*3], maxval), G: scale(px[i*3+1], maxval), B: scale(px[i*3+2], maxval), A: 255})
	}
	return img, nil
}

func isSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

func scale(v byte, maxval int) byte {
	if maxval == 255 {
		return v
	}
	return byte(min(int(v)*255/maxval, 255)) //nolint:gosec // G115: clamped to a byte
}
