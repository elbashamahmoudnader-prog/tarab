package main

import (
	"fmt"
	"os"
	"encoding/binary"
	"math"
	"organ/engine"
)

func main() {
	e := engine.New()
	e.Lock()
	for i := range engine.Insts {
		e.TestVoice(i, 261.6256, 0.1+float64(i)*1.2, 0.8)
	}
	e.Unlock()
	out := make([]float32, 20*44100*2)
	e.Render(out)
	web, _ := os.ReadFile("/tmp/nat/web_inst.raw")
	for i := range engine.Insts {
		s := int((0.1 + float64(i)*1.2) * 44100)
		n := int(1.1 * 44100)
		var g, w [3]float64
		var gc, wc float64
		for k := 0; k < n; k++ {
			x := float64(out[2*(s+k)])
			y := float64(int16(binary.LittleEndian.Uint16(web[2*(s+k):]))) / 32768
			g[0] += x * x
			w[0] += y * y
			g[1] = math.Max(g[1], math.Abs(x))
			w[1] = math.Max(w[1], math.Abs(y))
			if k > 0 {
				gc += math.Abs(x - float64(out[2*(s+k-1)]))
				wc += math.Abs(y - float64(int16(binary.LittleEndian.Uint16(web[2*(s+k-1):])))/32768)
			}
		}
		fmt.Printf("%-10s rms go %.4f web %.4f ratio %.2f | peak go %.3f web %.3f | roughness go %.0f web %.0f\n", engine.Insts[i].ID, math.Sqrt(g[0]/float64(n)), math.Sqrt(w[0]/float64(n)), math.Sqrt(g[0]/w[0]), g[1], w[1], gc, wc)
	}
}
