# Step 6

All clean, neat and tidy. Let's make it a game!

## Update the index page

Let's edit our `index.html`, as we always do:

```html
.
.
    <title>GoDom Tutorial Step 8</title>
.
.
```

## Turning this into a game

To make this a game, we need a few things. First thing is we need collision detection. The point of the game is to avoid getting snagged in the trees, but also to avoid making the balloon go out of the screen. So we will need to check if we are too low or too high. Too high is easy, but too low depends on the height of the tree under us, so that will vary.

### Things that go bump

Also, since we'll be doing collision detection, I think we'll need a debug flag so we can visually inspect how the collisions work. Towards that end, let's add another constant to `main.go` where we have the screen width and height already:

```go
isDebugging  = true
```

We set it to true for now, because we will be debugging our collision detection code in this session. We also need to keep track of how high a balloon is, so in `balloon.go` we add a new constant for that: 

```go 
const BALLOON_TOP_OFFSET = 170
```

Then we update `drawBalloon` to use it:

```go
func drawBalloon(pos BalloonStatus, ctx dom.Context2D) {
	// first we render the basket
	ctx.FillStyle("brown")
	ctx.FillRect(pos.X-BASKET_HALF_WIDTH, pos.Y, BASKET_WIDTH, BASKET_HEIGHT)

	// now the balloon
	ctx.FillStyle("#28DD28")
	ctx.BeginPath()
	ctx.MoveTo(pos.X, pos.Y)                                                                  // middle of the balloon
	ctx.QuadraticCurveTo(pos.X-60, pos.Y-50, pos.X-50, pos.Y-100)                             // bottom-left
	ctx.QuadraticCurveTo(pos.X-25, pos.Y-BALLOON_TOP_OFFSET, pos.X, pos.Y-BALLOON_TOP_OFFSET) // top-left to apex
	ctx.QuadraticCurveTo(pos.X+25, pos.Y-BALLOON_TOP_OFFSET, pos.X+50, pos.Y-100)             // apex to right
	ctx.QuadraticCurveTo(pos.X+60, pos.Y-50, pos.X, pos.Y)                                    // right down to middle
	ctx.ClosePath()
	ctx.Fill()
}
```

And with that, we can now determine exactly how high or low our balloon is. We still need to have those debug shapes, so let's get to that quickly. In the `game.go` file, we have a `render` function we can update:

```go
func (b *BalloonGame) render() {
	b.drawGameBackground()
	drawBalloon(b.balloonStatus, b.ctx)
	b.treeManager.Render(b.ctx)

	if isDebugging {
		b.drawDebugShapes()
	}
}
```

And of course, we will need to supply the `drawDebugShapes` function, so place this at the bottom of the `game.go` file:

```go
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
```

The `canopyCircle` function you need is:

```go
func canopyCircle(t TreePosition) (cx, cy, r float64) {
	h := float64(t.Size)
	return t.X, canvasHeight - h*1.05, h * 0.5
}
```

What we do in `drawDebugShapes` is we draw a circle that covers most of the canopy of the each tree, and then we draw a bounding box around the balloon basket. We do this because the basket could hit a tree, which is bad, but we also make it a little forgiving by tuning the size of the collision circle. 

### Hitting the ceiling

We can now see what's going on, but we still don't check whether the balloon goes out of bounds! A player could simply float the balloon higher and higher and never hit a tree and that makes our game too boring. So we introduce an artificial constraint: The balloon may not leave the screen. Going out of bounds is an instant fail. How do we do this?

Still in `game.go`, we need to add a function to check if our balloon has hit the top of the ceiling:

```go
func (b *BalloonGame) hitsCeiling() bool {
	return b.balloonStatus.Y < BALLOON_TOP_OFFSET
}
```

Ok so how does this work?  If the balloon's Y position (how far up or down it is), is bigger than the height of the balloon, then we are good! So all we need to do is make sure our Y position is never smaller than the balloon top offset. We set out offset to 170, so as long as there is at least that much room, the balloon fits. Remember Y starts at 0 at the top, then increases towards the bottom. With a Y value of 170, our balloon just fits, so we are good. With a Y value of 169, it no longer fits, and the function returns true. 

We'll use this function a little bit later, I think we should dig into how to check if we've hit a tree next.

### Crashing into trees

Hitting trees is a bit more involved, since we can't just rely on the balloon height alone, trees have varying height and shapes. When looking at how to detect a crash, we fortunately only have to worry about the basket, which is handy, since it's a box! Our first job is to determine the size of the basket, which we do using our constants and the known position of the balloon. We do it this way so that if we tweak the basket, the formula automatically adjusts.

Once we have the box dimensions, we loop through our trees and check if the basket is within a certain distance of the centre of the canopy. This gives the player a bit of breathing room, so the game isn't too punishing, but still detects crashes well enough to keep things somewhat challenging. We use pure math instead of function calls, because this is a game and framerate is important. Not that it would matter in this particular game, but in more complex games, you want to save as much time as possible when it comes to calculations.

```go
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
```

### Crashing things

Ok, we have two functions to detect collisions, let's put them to work. Still in `game.go`, we will update the `Tick` function and then also introduce a `reset` function. If we detect a collision, we call `reset`. We'll add more to the reset process later, for now, we just want to get collision detection working for us:

```go
func (b *BalloonGame) Tick() {
	b.balloonStatus.Update()
	b.treeManager.Update()

	if b.hitsCeiling() || b.hitsTree() {
		b.reset()
	}
	b.render()
}

func (b *BalloonGame) reset() {
	b.balloonStatus = BalloonStatus{X: 200, Y: 200}
	b.treeManager = *NewTreeManager()
}
```

Ok so putting it all together, we now have a way to render our collision zones and we check for collisions on each tick. This forms the foundation of what we need to turn this into a game!

You should get this in your browser:

![Step 8 Screenshot](step8.png)

As always, the source code is available if you run into challenges.

## That's it for this one

Let's go to Step 9 when you are ready:  [Step 9](../step_9/)
