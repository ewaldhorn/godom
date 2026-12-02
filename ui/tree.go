// Package ui provides an immediate mode layout builder backed by a retained
// application state loop and batched WebGL2 rendering.
package ui

import (
	"unicode/utf8"

	"github.com/ewaldhorn/godom/colour"
	"github.com/ewaldhorn/godom/webgl/quads"
)

// Direction controls main axis layout flow inside a container node.
type Direction uint8

const (
	DirCol Direction = iota
	DirRow
)

// Align controls cross axis alignment of children inside a container node.
type Align uint8

const (
	AlignStretch Align = iota
	AlignStart
	AlignCenter
	AlignEnd
)

// Justify controls main axis distribution of children when extra space remains.
type Justify uint8

const (
	JustifyStart Justify = iota
	JustifyCenter
	JustifyEnd
	JustifySpaceBetween
)

// Breakpoint classifies logical viewport width into responsive layout tiers.
type Breakpoint uint8

const (
	BreakpointCompact Breakpoint = iota // width < 640px (phones)
	BreakpointMedium                    // 640px <= width < 1024px (tablets)
	BreakpointWide                      // width >= 1024px (desktops)
)

type textLine struct {
	start int
	end   int
	width float32
}

// Node stores layout, style, and interaction state inside a flat Frame arena.
type Node struct {
	Parent      int
	FirstChild  int
	LastChild   int
	NextSibling int
	PrevSibling int

	Dir      Direction
	FlexWrap bool
	Align    Align
	Justify  Justify
	StyleW   float32
	StyleH   float32
	MinW     float32
	MinH     float32
	MaxW     float32
	MaxH     float32
	FlexGrow float32
	FillW    bool
	FillH    bool

	PadTop    float32
	PadRight  float32
	PadBottom float32
	PadLeft   float32
	Gap       float32

	Clip           bool
	ScrollY        float32
	ShowScrollbar  bool
	ScrollbarTrack [4]float32
	ScrollbarThumb [4]float32
	scrollTarget   *float32

	Bg             [4]float32
	HoverBg        [4]float32
	Border         [4]float32
	FocusBorder    [4]float32
	ShadowColor    [4]float32
	HasHoverBg     bool
	HasFocusBorder bool
	BorderWidth    float32
	Radius         float32
	ShadowBlur     float32
	ShadowOffsetX  float32
	ShadowOffsetY  float32

	Text             string
	Placeholder      string
	PlaceholderColor [4]float32
	Font             string
	TextColor        [4]float32
	TextCenter       bool
	Wrap             bool
	LineGap          float32
	hasLineGap       bool
	FirstLine        int
	LineCount        int
	wrapW            float32
	ShowCaret        bool
	CaretColor       [4]float32

	HasPos        bool
	ClampViewport bool
	PosX, PosY    float32

	FocusKey   string
	ClickIdx   int
	ClickAtIdx int
	MoveIdx    int
	LeaveIdx   int
	PaintIdx   int
	WheelIdx   int
	KeyIdx     int
	DragIdx    int
	Hovered    bool

	textW      float32
	textH      float32
	intrinsicW float32
	intrinsicH float32
	contentH   float32

	OutX float32
	OutY float32
	OutW float32
	OutH float32
}

// Frame is a reusable UI node arena reset on every rendered frame without heap churn.
type Frame struct {
	nodes       []Node
	lines       []textLine
	overlays    []int
	root        int
	theme       Theme
	clicks      []func()
	clicksAt    []func(x, y float32)
	moves       []func(x, y float32)
	leaves      []func()
	paints      []func(PaintContext)
	wheels      []func(float32)
	keys        []func(string)
	drags       []func(relX, relY float32)
	prevHover   []bool
	flexMain    []float32
	flexLocked  []bool
	focusedKey  string
	lastHoverID int
	measurer    TextMeasurer
	dpr         float64
	viewportW   float32
	viewportH   float32
}

// NewFrame allocates a reusable Frame arena with an optional initial node capacity.
func NewFrame(initialCap ...int) *Frame {
	capNodes := 256
	if len(initialCap) > 0 && initialCap[0] > 0 {
		capNodes = initialCap[0]
	}
	return &Frame{
		nodes:       make([]Node, 0, capNodes),
		lines:       make([]textLine, 0, 64),
		overlays:    make([]int, 0, 4),
		root:        -1,
		theme:       DarkTheme(),
		clicks:      make([]func(), 0, 32),
		clicksAt:    make([]func(float32, float32), 0, 8),
		moves:       make([]func(float32, float32), 0, 8),
		leaves:      make([]func(), 0, 8),
		paints:      make([]func(PaintContext), 0, 8),
		wheels:      make([]func(float32), 0, 8),
		keys:        make([]func(string), 0, 8),
		drags:       make([]func(float32, float32), 0, 8),
		prevHover:   make([]bool, 0, capNodes),
		flexMain:    make([]float32, 0, 32),
		flexLocked:  make([]bool, 0, 32),
		lastHoverID: -1,
	}
}

// Reset clears node/callback references and rewinds slices while keeping their allocated capacity.
func (f *Frame) Reset() {
	clear(f.nodes)
	clear(f.clicks)
	clear(f.clicksAt)
	clear(f.moves)
	clear(f.leaves)
	clear(f.paints)
	clear(f.wheels)
	clear(f.keys)
	clear(f.drags)
	f.nodes = f.nodes[:0]
	f.lines = f.lines[:0]
	f.overlays = f.overlays[:0]
	f.clicks = f.clicks[:0]
	f.clicksAt = f.clicksAt[:0]
	f.moves = f.moves[:0]
	f.leaves = f.leaves[:0]
	f.paints = f.paints[:0]
	f.wheels = f.wheels[:0]
	f.keys = f.keys[:0]
	f.drags = f.drags[:0]
	f.prevHover = f.prevHover[:0]
	f.flexMain = f.flexMain[:0]
	f.flexLocked = f.flexLocked[:0]
	f.root = -1
	f.lastHoverID = -1
}

// Theme returns the active Theme for this Frame.
func (f *Frame) Theme() Theme { return f.theme }

// SetTheme sets the active Theme for this Frame.
func (f *Frame) SetTheme(t Theme) { f.theme = t }

// SetViewport records logical CSS viewport dimensions for responsive layout and queries.
func (f *Frame) SetViewport(w, h float32) {
	f.viewportW = max(w, 0)
	f.viewportH = max(h, 0)
}

// ViewportW returns the logical CSS viewport width recorded on this Frame.
func (f *Frame) ViewportW() float32 { return f.viewportW }

// ViewportH returns the logical CSS viewport height recorded on this Frame.
func (f *Frame) ViewportH() float32 { return f.viewportH }

// Breakpoint classifies the current ViewportW into compact, medium, or wide layout tiers.
// Unset headless frames (ViewportW == 0) report BreakpointWide.
func (f *Frame) Breakpoint() Breakpoint {
	if f.viewportW > 0 && f.viewportW < 640 {
		return BreakpointCompact
	}
	if f.viewportW >= 640 && f.viewportW < 1024 {
		return BreakpointMedium
	}
	return BreakpointWide
}

// Mount renders a Component into this Frame and returns its resulting View.
func (f *Frame) Mount(c Component) View {
	if c == nil {
		return f.Div()
	}
	return c.Render(f)
}

// Overlay registers v as a floating overlay root laid out above the main UI tree.
// Overlays escape parent Clip bounds, render last, and receive pointer hit tests first.
func (f *Frame) Overlay(v View) View {
	if v.f != f || v.id < 0 || v.id >= len(f.nodes) {
		return v
	}
	for cur := f.root; cur != -1; cur = f.nodes[cur].Parent {
		if cur == v.id {
			f.root = -1
			break
		}
	}
	f.overlays = append(f.overlays, v.id)
	return v
}

// NodeCount returns the number of UI nodes allocated in the current frame.
func (f *Frame) NodeCount() int { return len(f.nodes) }

// Root returns the root node index, or -1 if empty.
func (f *Frame) Root() int { return f.root }

// NodeAt returns a pointer to the node at index id for inspection or testing.
func (f *Frame) NodeAt(id int) *Node {
	if id < 0 || id >= len(f.nodes) {
		return nil
	}
	return &f.nodes[id]
}

// SetRoot explicitly marks v as the root view of the frame.
func (f *Frame) SetRoot(v View) {
	if v.f == f && v.id >= 0 && v.id < len(f.nodes) {
		f.root = v.id
	}
}

// FocusedKey returns the FocusKey of the currently focused view, or "".
func (f *Frame) FocusedKey() string { return f.focusedKey }

// SetFocusedKey sets the active FocusKey for keyboard routing and focus styling.
func (f *Frame) SetFocusedKey(key string) { f.focusedKey = key }

// IsFocused reports whether key matches the currently focused view.
func (f *Frame) IsFocused(key string) bool {
	return key != "" && f.focusedKey == key
}

func (f *Frame) addNode(n Node) View {
	id := len(f.nodes)
	n.Parent = -1
	n.FirstChild = -1
	n.LastChild = -1
	n.NextSibling = -1
	n.PrevSibling = -1
	n.FirstLine = -1
	n.ClickIdx = -1
	n.ClickAtIdx = -1
	n.MoveIdx = -1
	n.LeaveIdx = -1
	n.PaintIdx = -1
	n.WheelIdx = -1
	n.KeyIdx = -1
	n.DragIdx = -1
	f.nodes = append(f.nodes, n)
	if f.root == -1 {
		f.root = id
	}
	return View{f: f, id: id}
}

// Div creates a vertical container view.
func (f *Frame) Div() View {
	return f.addNode(Node{
		Dir:   DirCol,
		Align: AlignStretch,
	})
}

// Spacer creates an expanding empty view with FlexGrow(1).
func (f *Frame) Spacer() View {
	return f.Div().Grow(1)
}

// Text creates a leaf view displaying a single line (or wrapped paragraph) of text.
func (f *Frame) Text(s string) View {
	return f.addNode(Node{
		Dir:       DirCol,
		Align:     AlignStart,
		Text:      s,
		Font:      "14px sans-serif",
		TextColor: [4]float32{0.95, 0.97, 1.0, 1.0},
	})
}

// Button creates a padded, rounded interactive text button view.
func (f *Frame) Button(label string) View {
	return f.addNode(Node{
		Dir:        DirRow,
		Align:      AlignCenter,
		Text:       label,
		Font:       "600 14px sans-serif",
		TextColor:  [4]float32{0.95, 0.97, 1.0, 1.0},
		TextCenter: true,
		PadLeft:    14,
		PadRight:   14,
		PadTop:     8,
		PadBottom:  8,
		Radius:     6,
	})
}

// TextInput creates a focusable single line text input backed by value.
func (f *Frame) TextInput(key string, value *string, placeholder string, onSubmit func(string)) View {
	current := ""
	if value != nil {
		current = *value
	}
	v := f.addNode(Node{
		Dir:              DirRow,
		Align:            AlignCenter,
		Clip:             true,
		Text:             current,
		Placeholder:      placeholder,
		PlaceholderColor: [4]float32{0.48, 0.56, 0.70, 1.0},
		Font:             "14px sans-serif",
		TextColor:        [4]float32{0.95, 0.97, 1.0, 1.0},
		PadLeft:          12,
		PadRight:         12,
		PadTop:           8,
		PadBottom:        8,
		MinH:             36,
		Radius:           6,
		Bg:               [4]float32{0.07, 0.10, 0.17, 1.0},
		Border:           [4]float32{0.22, 0.29, 0.42, 1.0},
		FocusBorder:      [4]float32{0.22, 0.74, 0.97, 1.0},
		HasFocusBorder:   true,
		BorderWidth:      1.5,
		FocusKey:         key,
		ShowCaret:        true,
		CaretColor:       [4]float32{0.95, 0.97, 1.0, 1.0},
	})

	return v.OnKey(func(k string) {
		if value == nil {
			return
		}
		switch k {
		case "Backspace":
			if len(*value) > 0 {
				_, size := utf8.DecodeLastRuneInString(*value)
				*value = (*value)[:len(*value)-size]
			}
		case "Enter":
			if onSubmit != nil {
				onSubmit(*value)
			}
		default:
			if utf8.RuneCountInString(k) == 1 {
				*value += k
			}
		}
	})
}

// Toggle creates a stateful switch control with a label, flipping checked on click.
func (f *Frame) Toggle(label string, checked *bool, accent [4]float32, onChange ...func(bool)) View {
	isOn := checked != nil && *checked
	trackBg := [4]float32{0.20, 0.25, 0.36, 1.0}
	just := JustifyStart
	if isOn {
		trackBg = accent
		just = JustifyEnd
	}

	track := f.Div().Row().AlignCenter().Justify(just).Size(40, 22).Pad(3).
		Bg(trackBg).Radius(11).
		Child(
			f.Div().Size(16, 16).Radius(8).Bg([4]float32{0.97, 0.98, 1.0, 1.0}),
		)

	row := f.Div().Row().AlignCenter().Gap(10).PadXY(4, 4).Radius(6).
		HoverBg([4]float32{0.16, 0.21, 0.33, 0.65}).
		Children(
			track,
			f.Text(label).Font("14px sans-serif").Color([4]float32{0.90, 0.94, 0.98, 1.0}),
		)

	return row.OnClick(func() {
		if checked == nil {
			return
		}
		*checked = !*checked
		for _, cb := range onChange {
			if cb != nil {
				cb(*checked)
			}
		}
	})
}

// Slider creates an interactive horizontal range slider backed by value in [minVal, maxVal].
func (f *Frame) Slider(value *float32, minVal, maxVal float32, accent [4]float32, onChange ...func(float32)) View {
	span := maxVal - minVal
	frac := float32(0)
	if value != nil && span > 0 {
		frac = min(max((*value-minVal)/span, 0), 1)
	}

	leftSeg := f.Div().H(6).Radius(3).Bg(accent)
	if frac > 0.001 {
		leftSeg.Grow(frac)
	} else {
		leftSeg.W(0)
	}

	thumb := f.Div().Size(16, 16).Radius(8).
		Bg([4]float32{0.96, 0.98, 1.0, 1.0}).
		Border(2, accent)

	rightSeg := f.Div().H(6).Radius(3).Bg([4]float32{0.20, 0.25, 0.36, 1.0})
	if 1.0-frac > 0.001 {
		rightSeg.Grow(1.0 - frac)
	} else {
		rightSeg.W(0)
	}

	return f.Div().Row().AlignCenter().MinW(60).H(24).Children(leftSeg, thumb, rightSeg).
		OnDrag(func(relX, _ float32) {
			if value == nil || span <= 0 {
				return
			}
			v := minVal + min(max(relX, 0), 1)*span
			*value = v
			for _, cb := range onChange {
				if cb != nil {
					cb(v)
				}
			}
		})
}

// View is a lightweight value handle into a Frame node arena, supporting fluent
// chaining without heap allocations.
type View struct {
	f  *Frame
	id int
}

// ID returns the underlying node index inside the Frame.
func (v View) ID() int { return v.id }

func (v View) node() *Node {
	if v.f == nil || v.id < 0 || v.id >= len(v.f.nodes) {
		return nil
	}
	return &v.f.nodes[v.id]
}

// Row arranges child views horizontally.
func (v View) Row() View {
	if n := v.node(); n != nil {
		n.Dir = DirRow
	}
	return v
}

// Col arranges child views vertically.
func (v View) Col() View {
	if n := v.node(); n != nil {
		n.Dir = DirCol
	}
	return v
}

// FlexWrap enables multi line wrapping along the horizontal axis for DirRow containers.
func (v View) FlexWrap() View {
	if n := v.node(); n != nil {
		n.FlexWrap = true
	}
	return v
}

// Align sets the cross axis alignment for children.
func (v View) Align(a Align) View {
	if n := v.node(); n != nil {
		n.Align = a
	}
	return v
}

// AlignStart aligns children to the start of the cross axis.
func (v View) AlignStart() View { return v.Align(AlignStart) }

// AlignCenter centers children along the cross axis.
func (v View) AlignCenter() View { return v.Align(AlignCenter) }

// AlignEnd aligns children to the end of the cross axis.
func (v View) AlignEnd() View { return v.Align(AlignEnd) }

// AlignStretch stretches children across the cross axis.
func (v View) AlignStretch() View { return v.Align(AlignStretch) }

// Justify sets main axis child distribution.
func (v View) Justify(j Justify) View {
	if n := v.node(); n != nil {
		n.Justify = j
	}
	return v
}

// JustifyCenter centers children along the main axis.
func (v View) JustifyCenter() View { return v.Justify(JustifyCenter) }

// JustifyEnd packs children at the end of the main axis.
func (v View) JustifyEnd() View { return v.Justify(JustifyEnd) }

// JustifyBetween distributes remaining space evenly between children.
func (v View) JustifyBetween() View { return v.Justify(JustifySpaceBetween) }

// W sets an explicit width in CSS pixels.
func (v View) W(w float32) View {
	if n := v.node(); n != nil {
		n.StyleW = w
	}
	return v
}

// H sets an explicit height in CSS pixels.
func (v View) H(h float32) View {
	if n := v.node(); n != nil {
		n.StyleH = h
	}
	return v
}

// Size sets both explicit width and height in CSS pixels.
func (v View) Size(w, h float32) View {
	if n := v.node(); n != nil {
		n.StyleW = w
		n.StyleH = h
	}
	return v
}

// MinW sets a minimum width in CSS pixels.
func (v View) MinW(w float32) View {
	if n := v.node(); n != nil {
		n.MinW = w
	}
	return v
}

// MinH sets a minimum height in CSS pixels.
func (v View) MinH(h float32) View {
	if n := v.node(); n != nil {
		n.MinH = h
	}
	return v
}

// MaxW sets a maximum width in CSS pixels.
func (v View) MaxW(w float32) View {
	if n := v.node(); n != nil {
		n.MaxW = w
	}
	return v
}

// MaxH sets a maximum height in CSS pixels.
func (v View) MaxH(h float32) View {
	if n := v.node(); n != nil {
		n.MaxH = h
	}
	return v
}

// Grow assigns a flex grow weight along the parent main axis.
func (v View) Grow(factor float32) View {
	if n := v.node(); n != nil {
		n.FlexGrow = factor
	}
	return v
}

// FillW requests full available width from the parent container.
func (v View) FillW() View {
	if n := v.node(); n != nil {
		n.FillW = true
	}
	return v
}

// FillH requests full available height from the parent container.
func (v View) FillH() View {
	if n := v.node(); n != nil {
		n.FillH = true
	}
	return v
}

// Fill requests both full available width and height from the parent container.
func (v View) Fill() View {
	if n := v.node(); n != nil {
		n.FillW = true
		n.FillH = true
	}
	return v
}

// Pad applies uniform padding on all four sides.
func (v View) Pad(all float32) View {
	return v.PadTRBL(all, all, all, all)
}

// PadXY applies horizontal and vertical padding.
func (v View) PadXY(hx, vy float32) View {
	return v.PadTRBL(vy, hx, vy, hx)
}

// PadTRBL applies top, right, bottom, and left padding.
func (v View) PadTRBL(top, right, bottom, left float32) View {
	if n := v.node(); n != nil {
		n.PadTop = top
		n.PadRight = right
		n.PadBottom = bottom
		n.PadLeft = left
	}
	return v
}

// Gap sets spacing between adjacent child views along the main axis.
func (v View) Gap(g float32) View {
	if n := v.node(); n != nil {
		n.Gap = g
	}
	return v
}

// Clip enables clipping of child rendering and hit testing to this view's bounding box.
func (v View) Clip() View {
	if n := v.node(); n != nil {
		n.Clip = true
	}
	return v
}

// ScrollY applies a vertical scroll offset in CSS pixels to clipped children.
func (v View) ScrollY(offset float32) View {
	if n := v.node(); n != nil {
		n.ScrollY = offset
	}
	return v
}

// Scrollbar displays a vertical scrollbar thumb when child content overflows a clipped container.
func (v View) Scrollbar() View {
	if n := v.node(); n != nil {
		n.ShowScrollbar = true
		if n.ScrollbarTrack[3] == 0 {
			n.ScrollbarTrack = [4]float32{0.08, 0.11, 0.18, 0.75}
		}
		if n.ScrollbarThumb[3] == 0 {
			n.ScrollbarThumb = [4]float32{0.35, 0.44, 0.60, 0.90}
		}
	}
	return v
}

// ScrollbarColors customizes the scrollbar track and thumb RGBA colors and enables the scrollbar.
func (v View) ScrollbarColors(track, thumb [4]float32) View {
	if n := v.node(); n != nil {
		n.ShowScrollbar = true
		n.ScrollbarTrack = track
		n.ScrollbarThumb = thumb
	}
	return v
}

// BindScroll enables clipping, a proportional vertical scrollbar, and automatic wheel scrolling
// clamped to the container's laid out content height.
func (v View) BindScroll(scrollY *float32) View {
	v.Clip().Scrollbar()
	if scrollY == nil {
		return v
	}
	if n := v.node(); n != nil {
		n.ScrollY = *scrollY
		n.scrollTarget = scrollY
	}
	return v.OnWheel(func(deltaY float32) {
		cur := v.node()
		if cur == nil {
			return
		}
		innerH := max(cur.OutH-cur.PadTop-cur.PadBottom, 0)
		maxScroll := max(cur.contentH-innerH, 0)
		*scrollY = min(max(*scrollY+deltaY*0.6, 0), maxScroll)
	})
}

// Bg sets the background RGBA color using normalized floats.
func (v View) Bg(col [4]float32) View {
	if n := v.node(); n != nil {
		n.Bg = col
	}
	return v
}

// BgColour sets the background color from a godom colour.Colour.
func (v View) BgColour(c colour.Colour) View {
	return v.Bg(quads.ColorFromColour(c))
}

// HoverBg sets the background RGBA color displayed while hovered.
func (v View) HoverBg(col [4]float32) View {
	if n := v.node(); n != nil {
		n.HoverBg = col
		n.HasHoverBg = true
	}
	return v
}

// HoverBgColour sets the hover background color from a godom colour.Colour.
func (v View) HoverBgColour(c colour.Colour) View {
	return v.HoverBg(quads.ColorFromColour(c))
}

// Border configures an inner border width and normalized RGBA color.
func (v View) Border(width float32, col [4]float32) View {
	if n := v.node(); n != nil {
		n.BorderWidth = width
		n.Border = col
	}
	return v
}

// Radius sets the corner radius in CSS pixels.
func (v View) Radius(r float32) View {
	if n := v.node(); n != nil {
		n.Radius = r
	}
	return v
}

// Shadow adds a directional drop shadow behind this view.
func (v View) Shadow(offsetX, offsetY, blur float32, col [4]float32) View {
	if n := v.node(); n != nil {
		n.ShadowOffsetX = offsetX
		n.ShadowOffsetY = offsetY
		n.ShadowBlur = blur
		n.ShadowColor = col
	}
	return v
}

// Font sets the CSS font string used to measure and rasterize text in this view.
func (v View) Font(font string) View {
	if n := v.node(); n != nil {
		n.Font = font
	}
	return v
}

// Color sets the text foreground RGBA color.
func (v View) Color(col [4]float32) View {
	if n := v.node(); n != nil {
		n.TextColor = col
	}
	return v
}

// TextCenter centers text horizontally inside the view's padded content box.
func (v View) TextCenter() View {
	if n := v.node(); n != nil {
		n.TextCenter = true
	}
	return v
}

// Wrap enables word wrapping across multiple lines constrained by the view width.
func (v View) Wrap() View {
	if n := v.node(); n != nil {
		n.Wrap = true
		if !n.hasLineGap {
			n.LineGap = 2
		}
	}
	return v
}

// LineGap sets extra vertical spacing in CSS pixels between wrapped text lines.
func (v View) LineGap(px float32) View {
	if n := v.node(); n != nil {
		n.LineGap = max(px, 0)
		n.hasLineGap = true
	}
	return v
}

// Placeholder sets placeholder text and color shown when Text is empty.
func (v View) Placeholder(s string, col [4]float32) View {
	if n := v.node(); n != nil {
		n.Placeholder = s
		n.PlaceholderColor = col
	}
	return v
}

// Caret enables and styles the text cursor when the view holds keyboard focus.
func (v View) Caret(col [4]float32) View {
	if n := v.node(); n != nil {
		n.ShowCaret = true
		n.CaretColor = col
	}
	return v
}

// FocusKey assigns a persistent focus identifier to this view for keyboard routing.
func (v View) FocusKey(key string) View {
	if n := v.node(); n != nil {
		n.FocusKey = key
	}
	return v
}

// FocusBorder sets the border color displayed when this view holds keyboard focus.
func (v View) FocusBorder(col [4]float32) View {
	if n := v.node(); n != nil {
		n.FocusBorder = col
		n.HasFocusBorder = true
	}
	return v
}

// OnClick registers a callback invoked when the view is clicked.
func (v View) OnClick(fn func()) View {
	if n := v.node(); n != nil && fn != nil {
		n.ClickIdx = len(v.f.clicks)
		v.f.clicks = append(v.f.clicks, fn)
	}
	return v
}

// OnWheel registers a callback invoked when a mouse wheel event targets this view.
func (v View) OnWheel(fn func(deltaY float32)) View {
	if n := v.node(); n != nil && fn != nil {
		n.WheelIdx = len(v.f.wheels)
		v.f.wheels = append(v.f.wheels, fn)
	}
	return v
}

// OnKey registers a callback invoked when a key is pressed while this view holds focus.
func (v View) OnKey(fn func(key string)) View {
	if n := v.node(); n != nil && fn != nil {
		n.KeyIdx = len(v.f.keys)
		v.f.keys = append(v.f.keys, fn)
	}
	return v
}

// OnDrag registers a pointer drag callback receiving normalized [0, 1] local coordinates.
func (v View) OnDrag(fn func(relX, relY float32)) View {
	if n := v.node(); n != nil && fn != nil {
		n.DragIdx = len(v.f.drags)
		v.f.drags = append(v.f.drags, fn)
	}
	return v
}

// Pos fixes the top left viewport position of an Overlay root.
func (v View) Pos(x, y float32) View {
	if n := v.node(); n != nil {
		n.HasPos = true
		n.PosX = x
		n.PosY = y
	}
	return v
}

// ClampToViewport keeps a positioned Overlay root within the viewport bounds with a small margin.
func (v View) ClampToViewport() View {
	if n := v.node(); n != nil {
		n.ClampViewport = true
	}
	return v
}

// OnPaint registers a custom drawing callback invoked after box/text emission and before children.
func (v View) OnPaint(fn func(PaintContext)) View {
	if n := v.node(); n != nil && fn != nil {
		n.PaintIdx = len(v.f.paints)
		v.f.paints = append(v.f.paints, fn)
	}
	return v
}

// OnClickAt registers a click callback receiving local CSS coordinates relative to this view.
func (v View) OnClickAt(fn func(localX, localY float32)) View {
	if n := v.node(); n != nil && fn != nil {
		n.ClickAtIdx = len(v.f.clicksAt)
		v.f.clicksAt = append(v.f.clicksAt, fn)
	}
	return v
}

// OnPointerMove registers a hover callback receiving local CSS coordinates relative to this view.
func (v View) OnPointerMove(fn func(localX, localY float32)) View {
	if n := v.node(); n != nil && fn != nil {
		n.MoveIdx = len(v.f.moves)
		v.f.moves = append(v.f.moves, fn)
	}
	return v
}

// OnPointerLeave registers a callback invoked when pointer hover leaves this view.
func (v View) OnPointerLeave(fn func()) View {
	if n := v.node(); n != nil && fn != nil {
		n.LeaveIdx = len(v.f.leaves)
		v.f.leaves = append(v.f.leaves, fn)
	}
	return v
}

// Child appends a single unattached child view to this container.
func (v View) Child(c View) View {
	if v.f == nil || c.f != v.f || v.id == c.id {
		return v
	}
	pn := v.node()
	cn := c.node()
	if pn == nil || cn == nil || cn.Parent != -1 {
		return v
	}
	// Guard against ancestor cycles and locate the top ancestor for root tracking.
	topID := v.id
	for cur := v.id; cur != -1; cur = v.f.nodes[cur].Parent {
		if cur == c.id {
			return v
		}
		topID = cur
	}
	cn.Parent = v.id
	cn.NextSibling = -1
	cn.PrevSibling = pn.LastChild
	if pn.FirstChild == -1 {
		pn.FirstChild = c.id
		pn.LastChild = c.id
	} else {
		v.f.nodes[pn.LastChild].NextSibling = c.id
		pn.LastChild = c.id
	}
	if v.f.root == c.id {
		v.f.root = topID
	}
	return v
}

// Children appends multiple child views to this container in order.
func (v View) Children(cs ...View) View {
	for _, c := range cs {
		v.Child(c)
	}
	return v
}
