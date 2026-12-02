package ui

// TextMeasurer computes logical CSS width and height for a text string at a given DPR.
type TextMeasurer interface {
	MeasureText(font, text string, dpr float64) (w, h float32)
}

func clampDim(val, minV, maxV float32) float32 {
	if minV > 0 && val < minV {
		val = minV
	}
	if maxV > 0 && val > maxV {
		val = maxV
	}
	return max(val, 0)
}

// Layout performs a two pass bottom up measurement and top down box placement across the tree.
func (f *Frame) Layout(rootW, rootH float32, dpr float64, measurer TextMeasurer) {
	if f.root < 0 || f.root >= len(f.nodes) {
		return
	}
	f.measure(f.root, dpr, measurer)
	f.place(f.root, 0, 0, max(rootW, 0), max(rootH, 0))
}

func (f *Frame) measure(id int, dpr float64, measurer TextMeasurer) {
	n := &f.nodes[id]
	if n.Text != "" && measurer != nil {
		n.textW, n.textH = measurer.MeasureText(n.Font, n.Text, dpr)
	} else {
		n.textW, n.textH = 0, 0
	}

	var childrenW, childrenH float32
	childCount := 0
	for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
		f.measure(cid, dpr, measurer)
		cn := &f.nodes[cid]
		childCount++
		if n.Dir == DirRow {
			childrenW += cn.intrinsicW
			childrenH = max(childrenH, cn.intrinsicH)
		} else {
			childrenW = max(childrenW, cn.intrinsicW)
			childrenH += cn.intrinsicH
		}
	}

	if childCount > 1 && n.Gap > 0 {
		totalGap := float32(childCount-1) * n.Gap
		if n.Dir == DirRow {
			childrenW += totalGap
		} else {
			childrenH += totalGap
		}
	}

	w := max(n.textW, childrenW) + n.PadLeft + n.PadRight
	h := max(n.textH, childrenH) + n.PadTop + n.PadBottom

	if n.StyleW > 0 {
		w = n.StyleW
	}
	if n.StyleH > 0 {
		h = n.StyleH
	}

	n.intrinsicW = clampDim(w, n.MinW, n.MaxW)
	n.intrinsicH = clampDim(h, n.MinH, n.MaxH)
}

func (f *Frame) childGrow(n *Node, isRow bool) float32 {
	g := n.FlexGrow
	if g > 0 {
		return g
	}
	if isRow && n.FillW && n.StyleW <= 0 {
		return 1
	}
	if !isRow && n.FillH && n.StyleH <= 0 {
		return 1
	}
	return 0
}

func (f *Frame) place(id int, x, y, w, h float32) {
	n := &f.nodes[id]
	n.OutX = x
	n.OutY = y
	n.OutW = w
	n.OutH = h

	if n.FirstChild == -1 {
		return
	}

	innerX := x + n.PadLeft
	innerY := y + n.PadTop
	innerW := max(w-n.PadLeft-n.PadRight, 0)
	innerH := max(h-n.PadTop-n.PadBottom, 0)
	isRow := n.Dir == DirRow

	availMain := innerH
	availCross := innerW
	if isRow {
		availMain = innerW
		availCross = innerH
	}

	childCount := 0
	var fixedMain, totalGrow float32
	for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
		cn := &f.nodes[cid]
		childCount++
		g := f.childGrow(cn, isRow)
		if g > 0 {
			totalGrow += g
		} else if isRow {
			fixedMain += cn.intrinsicW
		} else {
			fixedMain += cn.intrinsicH
		}
	}

	baseGap := n.Gap
	if childCount > 1 {
		fixedMain += float32(childCount-1) * baseGap
	}

	rem := max(availMain-fixedMain, 0)
	var mainCursor float32
	extraGap := baseGap
	if totalGrow == 0 {
		switch n.Justify {
		case JustifyCenter:
			mainCursor = rem * 0.5
		case JustifyEnd:
			mainCursor = rem
		case JustifySpaceBetween:
			if childCount > 1 {
				extraGap = baseGap + rem/float32(childCount-1)
			}
		}
	}

	scrollY := float32(0)
	if n.Clip {
		scrollY = n.ScrollY
	}

	for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
		cn := &f.nodes[cid]
		g := f.childGrow(cn, isRow)

		var mainSize float32
		if g > 0 && totalGrow > 0 {
			mainSize = rem * (g / totalGrow)
		} else if isRow {
			mainSize = cn.intrinsicW
		} else {
			mainSize = cn.intrinsicH
		}

		if isRow {
			mainSize = clampDim(mainSize, cn.MinW, cn.MaxW)
		} else {
			mainSize = clampDim(mainSize, cn.MinH, cn.MaxH)
		}

		var crossSize float32
		if isRow {
			switch {
			case cn.StyleH > 0:
				crossSize = cn.StyleH
			case cn.FillH || n.Align == AlignStretch:
				crossSize = availCross
			default:
				crossSize = cn.intrinsicH
			}
			crossSize = clampDim(crossSize, cn.MinH, cn.MaxH)
		} else {
			switch {
			case cn.StyleW > 0:
				crossSize = cn.StyleW
			case cn.FillW || n.Align == AlignStretch:
				crossSize = availCross
			default:
				crossSize = cn.intrinsicW
			}
			crossSize = clampDim(crossSize, cn.MinW, cn.MaxW)
		}

		var crossOff float32
		switch n.Align {
		case AlignCenter:
			crossOff = (availCross - crossSize) * 0.5
		case AlignEnd:
			crossOff = availCross - crossSize
		}

		var cx, cy, cw, ch float32
		if isRow {
			cx = innerX + mainCursor
			cy = innerY + crossOff - scrollY
			cw = mainSize
			ch = crossSize
		} else {
			cx = innerX + crossOff
			cy = innerY + mainCursor - scrollY
			cw = crossSize
			ch = mainSize
		}

		f.place(cid, cx, cy, cw, ch)
		mainCursor += mainSize + extraGap
	}
}

// HitTest returns the topmost visible node index containing logical CSS coordinate (x, y), or -1.
func (f *Frame) HitTest(x, y float32) int {
	if f.root < 0 || f.root >= len(f.nodes) {
		return -1
	}
	return f.hitTestNode(f.root, x, y)
}

func (f *Frame) hitTestNode(id int, x, y float32) int {
	n := &f.nodes[id]
	inside := x >= n.OutX && x < n.OutX+n.OutW && y >= n.OutY && y < n.OutY+n.OutH
	if n.Clip && !inside {
		return -1
	}
	if hit := f.hitChildrenReverse(n.FirstChild, x, y); hit != -1 {
		return hit
	}
	if inside {
		return id
	}
	return -1
}

func (f *Frame) hitChildrenReverse(childID int, x, y float32) int {
	if childID == -1 {
		return -1
	}
	if hit := f.hitChildrenReverse(f.nodes[childID].NextSibling, x, y); hit != -1 {
		return hit
	}
	return f.hitTestNode(childID, x, y)
}

// UpdateHover updates Hovered flags along the ancestor chain at (x, y) and reports whether the
// active hover target changed and whether a pointer cursor should be displayed.
func (f *Frame) UpdateHover(x, y float32) (changed bool, pointerCursor bool) {
	for i := range f.nodes {
		f.nodes[i].Hovered = false
	}

	hit := f.HitTest(x, y)
	activeHover := -1
	for cur := hit; cur != -1; cur = f.nodes[cur].Parent {
		n := &f.nodes[cur]
		if n.ClickIdx >= 0 {
			pointerCursor = true
		}
		if n.HasHoverBg || n.ClickIdx >= 0 {
			n.Hovered = true
			if activeHover == -1 {
				activeHover = cur
			}
		}
	}

	changed = activeHover != f.lastHoverID
	f.lastHoverID = activeHover
	return changed, pointerCursor
}

// DispatchClick invokes the nearest click handler along the ancestor chain at (x, y).
func (f *Frame) DispatchClick(x, y float32) bool {
	for cur := f.HitTest(x, y); cur != -1; cur = f.nodes[cur].Parent {
		if idx := f.nodes[cur].ClickIdx; idx >= 0 && idx < len(f.clicks) {
			f.clicks[idx]()
			return true
		}
	}
	return false
}

// DispatchWheel invokes the nearest wheel handler along the ancestor chain at (x, y).
func (f *Frame) DispatchWheel(x, y, deltaY float32) bool {
	for cur := f.HitTest(x, y); cur != -1; cur = f.nodes[cur].Parent {
		if idx := f.nodes[cur].WheelIdx; idx >= 0 && idx < len(f.wheels) {
			f.wheels[idx](deltaY)
			return true
		}
	}
	return false
}
