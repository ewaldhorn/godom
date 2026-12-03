package main

import (
	"math"

	"github.com/ewaldhorn/godom/dom"
)

// ------------------------------------------------------------------------------------------------
type BalloonGame struct {
	balloonStatus BalloonStatus
	treeManager   TreeManager
	ctx           dom.Context2D
}

// ------------------------------------------------------------------------------------------------
func NewGame(ctx dom.Context2D) *BalloonGame {
	game := &BalloonGame{
		balloonStatus: BalloonStatus{X: 200, Y: 200},
		treeManager:   *NewTreeManager(),
		ctx:           ctx,
	}
	return game
}

// ------------------------------------------------------------------------------------------------
func (b *BalloonGame) IsRising(state bool) {
	b.balloonStatus.IsRising = state
}

// ------------------------------------------------------------------------------------------------
func (b *BalloonGame) drawGameBackground() {
	b.ctx.ClearRect(0, 0, canvasWidth, canvasHeight)
	b.ctx.FillStyle("yellow")
	b.ctx.BeginPath()
	b.ctx.Arc(0.0, 0.0, 60.0, 0.0, 180.0, false)
	b.ctx.Fill()
}

// ------------------------------------------------------------------------------------------------
func (b *BalloonGame) render() {
	b.drawGameBackground()
	drawBalloon(b.balloonStatus, b.ctx)
	b.treeManager.Render(b.ctx)

	if isDebugging {
		b.drawDebugShapes()
	}
}

// ------------------------------------------------------------------------------------------------
func (b *BalloonGame) Tick() {
	b.balloonStatus.Update()
	b.treeManager.Update()

	if b.hitsCeiling() || b.hitsTree() {
		b.reset()
	}
	b.render()
}

// ------------------------------------------------------------------------------------------------
func (b *BalloonGame) reset() {
	b.balloonStatus = BalloonStatus{X: 200, Y: 200}
	b.treeManager = *NewTreeManager()
}

// ------------------------------------------------------------------------------------------------
// hitsCeiling checks if the top of our balloon has hit the top of the screen.
// We know we hit the ceiling if the difference between the top of the balloon and the top of
// the screen is nothing or less.
func (b *BalloonGame) hitsCeiling() bool {
	return b.balloonStatus.Y < BALLOON_TOP_OFFSET
}

// ------------------------------------------------------------------------------------------------
// hitsTree reports whether the basket touches any tree canopy. The basket is treated as a
// rectangle and the canopy as a circle.
//
// We need to check the basket's front AND back, you can come down too fast and hit a tree on
// the way down with the back of the basket, not just the front.
func (b *BalloonGame) hitsTree() bool {
	// first we get the balloon basket left and right, then the top and bottom
	bLeft, bRight := b.balloonStatus.X-BASKET_HALF_WIDTH, b.balloonStatus.X+BASKET_HALF_WIDTH
	bTop, bBottom := b.balloonStatus.Y, b.balloonStatus.Y+BASKET_HEIGHT

	for pos := range b.treeManager.trees {
		h := float64(b.treeManager.trees[pos].Size)
		cx := b.treeManager.trees[pos].X
		cy := canvasHeight - h*1.05
		r := h * 0.6

		// closest point on the basket rectangle to the canopy centre
		nx := math.Max(bLeft, math.Min(cx, bRight))
		ny := math.Max(bTop, math.Min(cy, bBottom))

		dx, dy := cx-nx, cy-ny
		if dx*dx+dy*dy <= r*r {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------------------------------------------
// canopyCircle returns the centre and radius used for tree collision checks and debug drawing.
func canopyCircle(t TreePosition) (cx, cy, r float64) {
	h := float64(t.Size)
	return t.X, canvasHeight - h*1.05, h * 0.5
}

// ------------------------------------------------------------------------------------------------
// drawDebugShapes outlines the collision shapes so they can be seen while playing.
func (b *BalloonGame) drawDebugShapes() {
	b.ctx.LineWidth(2)
	b.ctx.StrokeStyle("red")

	for _, t := range b.treeManager.trees {
		cx, cy, r := canopyCircle(t)
		b.ctx.BeginPath()
		b.ctx.Arc(cx, cy, r, 0, 2*math.Pi, false)
		b.ctx.Stroke()
	}

	bs := b.balloonStatus
	b.ctx.StrokeRect(bs.X-BASKET_HALF_WIDTH, bs.Y, BASKET_WIDTH, BASKET_HEIGHT)
}
