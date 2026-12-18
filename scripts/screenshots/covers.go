//go:build screenshots

package main

import (
	"encoding/pem"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// coverSize is the generated covers' edge, in pixels.
const coverSize = 512

// palettes are the generated covers' colours, two per cover.
var palettes = [][2]color.RGBA{
	{{255, 94, 98, 255}, {255, 195, 113, 255}}, // sunset
	{{58, 28, 113, 255}, {215, 109, 119, 255}}, // dusk
	{{0, 180, 219, 255}, {0, 131, 176, 255}},   // pool
	{{17, 153, 142, 255}, {56, 239, 125, 255}}, // mint
	{{142, 45, 226, 255}, {74, 0, 224, 255}},   // ultraviolet
	{{252, 70, 107, 255}, {63, 94, 251, 255}},  // neon
	{{247, 151, 30, 255}, {255, 210, 0, 255}},  // citrus
	{{20, 30, 48, 255}, {36, 59, 85, 255}},     // midnight
}

// startCoverServer serves /cover/<n>.png over TLS, and makes this process
// trust its certificate: the web chat only fetches cover art over https.
func startCoverServer() (*httptest.Server, error) {
	server := httptest.NewTLSServer(http.HandlerFunc(serveCover))

	certFile := filepath.Join(os.TempDir(), "djalgorhythm-screenshots-ca.pem")
	block := &pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}
	if err := os.WriteFile(certFile, pem.EncodeToMemory(block), 0o600); err != nil {
		server.Close()
		return nil, err
	}

	// Read once, on the first TLS handshake, which is after this.
	if err := os.Setenv("SSL_CERT_FILE", certFile); err != nil {
		server.Close()
		return nil, err
	}

	return server, nil
}

func serveCover(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/cover/"), ".png")

	n, err := strconv.Atoi(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "image/png")
	_ = png.Encode(w, cover(n))
}

// cover draws an abstract record sleeve: a diagonal gradient with a soft
// glowing circle, different for every n.
func cover(n int) image.Image {
	palette := palettes[n%len(palettes)]
	img := image.NewRGBA(image.Rect(0, 0, coverSize, coverSize))

	cx := float64(coverSize) * (0.3 + 0.4*math.Mod(float64(n)*0.37, 1))
	cy := float64(coverSize) * (0.3 + 0.4*math.Mod(float64(n)*0.61, 1))
	radius := float64(coverSize) * 0.28

	for y := range coverSize {
		for x := range coverSize {
			t := float64(x+y) / float64(2*coverSize)
			c := mix(palette[0], palette[1], t)

			d := math.Hypot(float64(x)-cx, float64(y)-cy) / radius
			glow := math.Max(0, 1-d)
			c = mix(c, color.RGBA{255, 255, 255, 255}, 0.55*glow*glow)

			if ring := math.Abs(d - 1.35); ring < 0.02 {
				c = mix(c, color.RGBA{255, 255, 255, 255}, 0.5)
			}

			img.SetRGBA(x, y, c)
		}
	}

	return img
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	lerp := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.RGBA{lerp(a.R, b.R), lerp(a.G, b.G), lerp(a.B, b.B), 255}
}
