// Command generate_day_sky draws the WYD-Go day sky and packs it as a WYS file.
//
//	go run tools/client-assets/generate_day_sky.go HEADER.wys OUTPUT.wys [COVER]
//
// HEADER.wys is an existing DXT1 sky texture without mipmaps. The tool copies
// its header. COVER is the cloud threshold: a lower value draws more clouds.
// The shipped Mesh/sky01.wys uses the default. The output is deterministic.
package main

import (
	"encoding/binary"
	"log"
	"math"
	"os"
	"strconv"
	"sync"
)

const W, H = 2048, 1024

func hash(x, y, z int) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + uint32(z)*2147483647
	h = (h ^ (h >> 13)) * 1274126177
	return float64((h^(h>>16))&0xffffff) / 0xffffff
}
func noise(x, y float64, z int) float64 {
	xi, yi := math.Floor(x), math.Floor(y)
	fx, fy := x-xi, y-yi
	s := func(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }
	fx, fy = s(fx), s(fy)
	a, b := int(xi), int(yi)
	l := func(p, q, t float64) float64 { return p + (q-p)*t }
	return l(l(hash(a, b, z), hash(a+1, b, z), fx), l(hash(a, b+1, z), hash(a+1, b+1, z), fx), fy)
}
func fbm(x, y float64, oct, seed int) float64 {
	v, a, t := 0.0, 0.5, 0.0
	for i := 0; i < oct; i++ {
		v += a * noise(x, y, seed+i)
		t += a
		x, y = x*1.62-y*1.18+17.3, x*1.18+y*1.62-9.1
		a *= 0.53
	}
	return v / t
}
func clamp(v, a, b float64) float64  { return math.Max(a, math.Min(b, v)) }
func smooth(a, b, v float64) float64 { t := clamp((v-a)/(b-a), 0, 1); return t * t * (3 - 2*t) }

var cover = 0.505

func density(x, y float64) float64 {
	wx, wy := fbm(x*.7, y*.7, 3, 40), fbm(x*.7+5, y*.7+9, 3, 60)
	big := fbm(x*0.55+wx*.9, y*0.55+wy*.9, 3, 3)
	d := fbm(x*1.5+wx, y*1.5+wy, 7, 11)
	return smooth(cover, cover+.20, d*.62+big*.42)
}

type c3 [3]float64

func mix(a, b c3, t float64) c3 {
	for i := range a {
		a[i] += (b[i] - a[i]) * t
	}
	return a
}

func main() {
	if len(os.Args) < 3 {
		log.Fatal("usage: generate_day_sky HEADER.wys OUTPUT.wys [COVER]")
	}
	if len(os.Args) > 3 {
		v, err := strconv.ParseFloat(os.Args[3], 64)
		if err != nil {
			log.Fatal(err)
		}
		cover = v
	}
	h, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	// A WYS file stores the DXT1 code in its encoded form, "2z73".
	if len(h) < 129 || string(h[:4]) != "WS10" || string(h[85:89]) != "2z73" {
		log.Fatal("HEADER.wys is not a DXT1 WYS texture")
	}
	img := make([]c3, W*H)
	fog := c3{28, 120, 189}
	zen, mid, low := c3{18, 74, 168}, c3{45, 128, 218}, c3{128, 196, 240}
	var wg sync.WaitGroup
	for p := 0; p < 4; p++ {
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			for y := p; y < H; y += 4 {
				v := float64(y) / H
				// Bottom band: the fog colour, so that distant ground blends.
				hz := 0.86
				e := clamp((hz-v)/hz, 0, 1)
				base := mix(mix(low, mid, smooth(0, .38, e)), zen, smooth(.3, 1, e))
				for x := 0; x < W; x++ {
					// The dome uses U 0.005 to 0.995 for one turn.
					a := ((float64(x)+.5)/W - .005) / .99 * 2 * math.Pi
					ang := .13 + e*1.35
					r := 1.15 / math.Tan(ang)
					px, py := math.Cos(a)*r+31, math.Sin(a)*r+47
					d := density(px, py)
					c := base
					if d > 0 {
						l := density(px-.10, py-.07)
						shade := clamp(.5+(d-l)*.9+(1-d)*.45, 0, 1)
						cloud := mix(c3{150, 178, 212}, c3{255, 255, 255}, shade)
						cloud = mix(cloud, low, .55*(1-smooth(0, .22, e)))
						c = mix(base, cloud, d*.93*smooth(0, .10, e))
					}
					c = mix(fog, c, smooth(0.02, .13, clamp((0.88-v)/0.88, 0, 1)))
					img[y*W+x] = c
				}
			}
		}(p)
	}
	wg.Wait()
	out := append([]byte{}, h[:129]...)
	binary.LittleEndian.PutUint32(out[13:], H)
	binary.LittleEndian.PutUint32(out[17:], W)
	to565 := func(c c3) uint16 {
		return uint16(clamp(math.Round(c[0]/255*31), 0, 31))<<11 | uint16(clamp(math.Round(c[1]/255*63), 0, 63))<<5 | uint16(clamp(math.Round(c[2]/255*31), 0, 31))
	}
	from := func(v uint16) c3 {
		return c3{float64(v>>11) * 255 / 31, float64(v>>5&63) * 255 / 63, float64(v&31) * 255 / 31}
	}
	for by := 0; by < H; by += 4 {
		for bx := 0; bx < W; bx += 4 {
			var px [16]c3
			var m c3
			for i := range px {
				px[i] = img[(by+i/4)*W+bx+i%4]
				for k := range m {
					m[k] += px[i][k] / 16
				}
			}
			ax := c3{1, 1, 1}
			for it := 0; it < 6; it++ {
				var n c3
				for _, q := range px {
					dot := 0.0
					for k := range q {
						dot += (q[k] - m[k]) * ax[k]
					}
					for k := range q {
						n[k] += (q[k] - m[k]) * dot
					}
				}
				l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
				if l < 1e-9 {
					break
				}
				ax = c3{n[0] / l, n[1] / l, n[2] / l}
			}
			lo, hi := 0.0, 0.0
			for _, q := range px {
				d := (q[0]-m[0])*ax[0] + (q[1]-m[1])*ax[1] + (q[2]-m[2])*ax[2]
				lo, hi = math.Min(lo, d), math.Max(hi, d)
			}
			end := func(t float64) uint16 { return to565(c3{m[0] + ax[0]*t, m[1] + ax[1]*t, m[2] + ax[2]*t}) }
			a, b := end(hi), end(lo)
			if a < b {
				a, b = b, a
			}
			var bits uint32
			if a != b {
				pa, pb := from(a), from(b)
				pal := [4]c3{pa, pb, mix(pa, pb, 1./3), mix(pa, pb, 2./3)}
				for i, q := range px {
					best, bd := 0, 1e18
					for j, w := range pal {
						d := (q[0]-w[0])*(q[0]-w[0]) + (q[1]-w[1])*(q[1]-w[1]) + (q[2]-w[2])*(q[2]-w[2])
						if d < bd {
							best, bd = j, d
						}
					}
					bits |= uint32(best) << (2 * i)
				}
			}
			out = binary.LittleEndian.AppendUint16(out, a)
			out = binary.LittleEndian.AppendUint16(out, b)
			out = binary.LittleEndian.AppendUint32(out, bits)
		}
	}
	if err := os.WriteFile(os.Args[2], out, 0o644); err != nil {
		log.Fatal(err)
	}
}
