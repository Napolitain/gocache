package main

import (
	"fmt"
	"image/color"
	"log"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	gocache "gocache"
)

const (
	PanelW  = 600
	PanelH  = 600
	WindowW = PanelW*2 + 2 // 2px divider
	WindowH = PanelH
	MaxIter = 256
)

type PixelKey struct{ X, Y int }

func mandelbrot(x, y int, cx, cy, zoom float64) color.RGBA {
	re := cx + (float64(x)-PanelW/2)/zoom
	im := cy + (float64(y)-PanelH/2)/zoom
	c := complex(re, im)
	z := complex(0, 0)
	var i int
	for i = 0; i < MaxIter; i++ {
		if real(z)*real(z)+imag(z)*imag(z) > 4 {
			break
		}
		z = z*z + c
	}
	if i == MaxIter {
		return color.RGBA{0, 0, 0, 255}
	}
	t := float64(i) / MaxIter
	return color.RGBA{
		R: uint8(9 * (1 - t) * t * t * t * 255),
		G: uint8(15 * (1 - t) * (1 - t) * t * t * 255),
		B: uint8(8.5 * (1 - t) * (1 - t) * (1 - t) * t * 255),
		A: 255,
	}
}

type Game struct {
	cx, cy float64
	zoom   float64

	dragging   bool
	dragStartX int
	dragStartY int
	dragCX     float64
	dragCY     float64

	// LEFT: Cache — map lookup on every pixel every frame
	cacheFunc func(PixelKey) color.RGBA

	// RIGHT: CachePtr — pointer grid built once, then just dereferenced
	cachePtrFunc func(PixelKey) *color.RGBA
	ptrGrid      [PanelW * PanelH]*color.RGBA
	gridDirty    bool

	cacheImg    *ebiten.Image
	cachePtrImg *ebiten.Image

	cacheRenderUs  int64
	ptrRenderUs    int64
}

func NewGame() *Game {
	g := &Game{
		cx:          -0.5,
		cy:          0,
		zoom:        200,
		cacheImg:    ebiten.NewImage(PanelW, PanelH),
		cachePtrImg: ebiten.NewImage(PanelW, PanelH),
	}
	g.resetCaches()
	return g
}

func (g *Game) resetCaches() {
	cx, cy, zoom := g.cx, g.cy, g.zoom
	g.cacheFunc = gocache.Cache(func(k PixelKey) color.RGBA {
		return mandelbrot(k.X, k.Y, cx, cy, zoom)
	})
	g.cachePtrFunc = gocache.CachePtr(func(k PixelKey) color.RGBA {
		return mandelbrot(k.X, k.Y, cx, cy, zoom)
	})
	g.gridDirty = true
}

func (g *Game) rebuildPtrGrid() {
	for y := 0; y < PanelH; y++ {
		for x := 0; x < PanelW; x++ {
			g.ptrGrid[y*PanelW+x] = g.cachePtrFunc(PixelKey{x, y})
		}
	}
	g.gridDirty = false
}

func (g *Game) Update() error {
	_, dy := ebiten.Wheel()
	if dy != 0 {
		if dy > 0 {
			g.zoom *= 1.1
		} else {
			g.zoom /= 1.1
		}
		g.resetCaches()
	}

	mx, my := ebiten.CursorPosition()
	if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
		if !g.dragging {
			g.dragging = true
			g.dragStartX = mx
			g.dragStartY = my
			g.dragCX = g.cx
			g.dragCY = g.cy
		} else {
			newCX := g.dragCX + float64(g.dragStartX-mx)/g.zoom
			newCY := g.dragCY + float64(g.dragStartY-my)/g.zoom
			if newCX != g.cx || newCY != g.cy {
				g.cx = newCX
				g.cy = newCY
				g.resetCaches()
			}
		}
	} else {
		g.dragging = false
	}

	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	pix := make([]byte, PanelW*PanelH*4)

	// LEFT: Cache — every pixel is a map lookup, every frame
	t0 := time.Now()
	for y := 0; y < PanelH; y++ {
		for x := 0; x < PanelW; x++ {
			c := g.cacheFunc(PixelKey{x, y})
			i := (y*PanelW + x) * 4
			pix[i], pix[i+1], pix[i+2], pix[i+3] = c.R, c.G, c.B, c.A
		}
	}
	g.cacheRenderUs = time.Since(t0).Microseconds()
	g.cacheImg.WritePixels(pix)

	// RIGHT: CachePtr — build pointer grid once on cold, then pure dereference
	t1 := time.Now()
	if g.gridDirty {
		g.rebuildPtrGrid() // cold: map lookups + Mandelbrot computation
	}
	for y := 0; y < PanelH; y++ {
		for x := 0; x < PanelW; x++ {
			c := *g.ptrGrid[y*PanelW+x] // hot: pointer dereference only
			i := (y*PanelW + x) * 4
			pix[i], pix[i+1], pix[i+2], pix[i+3] = c.R, c.G, c.B, c.A
		}
	}
	g.ptrRenderUs = time.Since(t1).Microseconds()
	g.cachePtrImg.WritePixels(pix)

	// draw panels side by side
	screen.DrawImage(g.cacheImg, nil)
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(PanelW+2), 0)
	screen.DrawImage(g.cachePtrImg, op)

	// divider
	ebitenutil.DrawRect(screen, float64(PanelW), 0, 2, float64(PanelH), color.RGBA{80, 80, 80, 255})

	// stats
	ebitenutil.DebugPrintAt(screen,
		fmt.Sprintf("Cache\nrender: %dµs\nFPS: %.0f", g.cacheRenderUs, ebiten.ActualFPS()),
		10, 10)
	ebitenutil.DebugPrintAt(screen,
		fmt.Sprintf("CachePtr\nrender: %dµs\nFPS: %.0f", g.ptrRenderUs, ebiten.ActualFPS()),
		PanelW+10, 10)
	ebitenutil.DebugPrintAt(screen,
		"drag to pan  |  scroll to zoom",
		PanelW/2-80, PanelH-18)

	// speedup ratio
	if g.ptrRenderUs > 0 {
		ratio := float64(g.cacheRenderUs) / float64(g.ptrRenderUs)
		ebitenutil.DebugPrintAt(screen,
			fmt.Sprintf("CachePtr is %.1fx faster (hot path)", ratio),
			PanelW/2-90, PanelH-32)
	}
}

func (g *Game) Layout(_, _ int) (int, int) {
	return WindowW, WindowH
}

func main() {
	ebiten.SetWindowSize(WindowW, WindowH)
	ebiten.SetWindowTitle("Cache vs CachePtr — Mandelbrot")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(NewGame()); err != nil {
		log.Fatal(err)
	}
}
