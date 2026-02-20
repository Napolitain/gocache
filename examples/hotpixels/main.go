package main

import (
	"fmt"
	"image/color"
	"log"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	gocache "gocache"
)

const (
	PanelW       = 400
	PanelH       = 400
	Gap          = 2
	BarH         = 55
	WindowW      = PanelW*2 + Gap
	WindowH      = PanelH + BarH
	ActiveRadius = 100 // glow zone radius around cursor
)

type PixelKey struct{ X, Y int }

// moderately expensive — trig loop so the cache is worth having
func computeColor(x, y int) color.RGBA {
	r, g, b := 0.0, 0.0, 0.0
	for i := 1; i <= 80; i++ {
		fi := float64(i)
		r += math.Sin(float64(x)*fi*0.004 + float64(y)*0.003)
		g += math.Cos(float64(y)*fi*0.004 + float64(x)*0.003)
		b += math.Sin(float64(x+y)*fi*0.003)
	}
	norm := func(v float64) uint8 { return uint8((v/80 + 1) * 127) }
	return color.RGBA{norm(r), norm(g), norm(b), 255}
}

type Game struct {
	mouseX, mouseY int

	// LEFT: Cache — map lookup on every pixel in zone, every frame
	cacheFunc func(PixelKey) color.RGBA

	// RIGHT: CachePtr — resolve pointer on first visit, dereference every frame
	cachePtrFunc func(PixelKey) *color.RGBA
	ptrGrid      [PanelW * PanelH]*color.RGBA // nil = not yet resolved

	cacheImg    *ebiten.Image
	cachePtrImg *ebiten.Image

	cacheUs    int64
	cachePtrUs int64

	// sink prevents the compiler from optimizing away cache reads
	sink    color.RGBA
	sinkPtr *color.RGBA
}

func NewGame() *Game {
	g := &Game{
		cacheImg:    ebiten.NewImage(PanelW, PanelH),
		cachePtrImg: ebiten.NewImage(PanelW, PanelH),
	}
	g.cacheFunc = gocache.Cache(func(k PixelKey) color.RGBA {
		return computeColor(k.X, k.Y)
	})
	g.cachePtrFunc = gocache.CachePtr(func(k PixelKey) color.RGBA {
		return computeColor(k.X, k.Y)
	})
	// pre-resolve all pointers so the right panel is always in hot path
	for y := 0; y < PanelH; y++ {
		for x := 0; x < PanelW; x++ {
			g.ptrGrid[y*PanelW+x] = g.cachePtrFunc(PixelKey{x, y})
		}
	}
	// warm the left cache too so both are measuring access, not computation
	for y := 0; y < PanelH; y++ {
		for x := 0; x < PanelW; x++ {
			g.cacheFunc(PixelKey{x, y})
		}
	}
	return g
}

func (g *Game) Update() error {
	g.mouseX, g.mouseY = ebiten.CursorPosition()
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	mx, my := g.mouseX, g.mouseY
	if mx >= PanelW+Gap {
		mx -= PanelW + Gap
	}

	pix := make([]byte, PanelW*PanelH*4)

	// LEFT: Cache — map lookup for every pixel, every frame
	t0 := time.Now()
	for y := 0; y < PanelH; y++ {
		for x := 0; x < PanelW; x++ {
			c := g.cacheFunc(PixelKey{x, y}) // map lookup
			g.sink = c
			dx, dy := x-mx, y-my
			brightness := math.Max(0.15, 1.0-math.Sqrt(float64(dx*dx+dy*dy))/ActiveRadius)
			i := (y*PanelW + x) * 4
			pix[i] = uint8(float64(c.R) * brightness)
			pix[i+1] = uint8(float64(c.G) * brightness)
			pix[i+2] = uint8(float64(c.B) * brightness)
			pix[i+3] = 255
		}
	}
	g.cacheUs = time.Since(t0).Microseconds()
	g.cacheImg.WritePixels(pix)

	// RIGHT: CachePtr — pointer dereference for every pixel, every frame
	t1 := time.Now()
	for y := 0; y < PanelH; y++ {
		for x := 0; x < PanelW; x++ {
			c := *g.ptrGrid[y*PanelW+x] // pointer dereference
			g.sinkPtr = g.ptrGrid[y*PanelW+x]
			dx, dy := x-mx, y-my
			brightness := math.Max(0.15, 1.0-math.Sqrt(float64(dx*dx+dy*dy))/ActiveRadius)
			i := (y*PanelW + x) * 4
			pix[i] = uint8(float64(c.R) * brightness)
			pix[i+1] = uint8(float64(c.G) * brightness)
			pix[i+2] = uint8(float64(c.B) * brightness)
			pix[i+3] = 255
		}
	}
	g.cachePtrUs = time.Since(t1).Microseconds()
	g.cachePtrImg.WritePixels(pix)

	// draw panels
	screen.DrawImage(g.cacheImg, nil)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(PanelW+Gap), 0)
	screen.DrawImage(g.cachePtrImg, op)

	ebitenutil.DrawRect(screen, float64(PanelW), 0, Gap, float64(PanelH), color.RGBA{40, 40, 40, 255})

	// bottom bar
	ebitenutil.DrawRect(screen, 0, float64(PanelH), float64(WindowW), float64(BarH), color.RGBA{15, 15, 15, 255})

	// render time bars (scale: 600µs = full panel width)
	const scale = 600.0
	cacheBarW := math.Min(float64(g.cacheUs)/scale*PanelW, PanelW)
	ptrBarW := math.Min(float64(g.cachePtrUs)/scale*PanelW, PanelW)
	ebitenutil.DrawRect(screen, 0, float64(PanelH+6), cacheBarW, 14, color.RGBA{220, 70, 50, 255})
	ebitenutil.DrawRect(screen, float64(PanelW+Gap), float64(PanelH+6), ptrBarW, 14, color.RGBA{50, 210, 110, 255})

	ebitenutil.DebugPrintAt(screen,
		fmt.Sprintf("Cache    %4dµs  FPS %.0f", g.cacheUs, ebiten.ActualFPS()),
		4, PanelH+24)
	ebitenutil.DebugPrintAt(screen,
		fmt.Sprintf("CachePtr %4dµs", g.cachePtrUs),
		PanelW+Gap+4, PanelH+24)

	if g.cachePtrUs > 0 && g.cacheUs > 0 {
		ratio := float64(g.cacheUs) / float64(g.cachePtrUs)
		ebitenutil.DebugPrintAt(screen,
			fmt.Sprintf("hot path is %.1fx faster — move mouse to reveal pixels", ratio),
			4, PanelH+38)
	} else {
		ebitenutil.DebugPrintAt(screen, "move mouse over the panels", 4, PanelH+38)
	}
}

func (g *Game) Layout(_, _ int) (int, int) { return WindowW, WindowH }

func main() {
	ebiten.SetWindowSize(WindowW*2, WindowH*2)
	ebiten.SetWindowTitle("Cache vs CachePtr — Hot Pixels")
	if err := ebiten.RunGame(NewGame()); err != nil {
		log.Fatal(err)
	}
}
