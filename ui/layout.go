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
	f.lines = f.lines[:0]
	f.measurer = measurer
	f.dpr = dpr
	f.measure(f.root, dpr, measurer)
	f.place(f.root, 0, 0, max(rootW, 0), max(rootH, 0))
}

func (f *Frame) wrapNodeText(id int, maxInnerW float32) (wrappedW, wrappedH float32) {
	n := &f.nodes[id]
	src := n.Text
	if src == "" {
		n.FirstLine = -1
		n.LineCount = 0
		n.wrapW = maxInnerW
		return 0, 0
	}
	if f.measurer == nil {
		return n.textW, n.textH
	}

	_, lineH := f.measurer.MeasureText(n.Font, "Hg", f.dpr)
	if lineH <= 0 {
		lineH = 16
	}

	firstLine := len(f.lines)
	pos := 0
	total := len(src)

	for pos <= total {
		// Find next explicit newline.
		paraEnd := pos
		for paraEnd < total && src[paraEnd] != '\n' {
			paraEnd++
		}

		// Wrap paragraph [pos, paraEnd) by space separated words.
		lineStart := pos
		for lineStart < paraEnd {
			// Skip leading spaces on wrapped continuation lines.
			for lineStart < paraEnd && src[lineStart] == ' ' {
				lineStart++
			}
			if lineStart >= paraEnd {
				break
			}

			lineEnd := lineStart
			var lineW float32
			cursor := lineStart
			for cursor < paraEnd {
				wordEnd := cursor
				for wordEnd < paraEnd && src[wordEnd] != ' ' {
					wordEnd++
				}
				candW, _ := f.measurer.MeasureText(n.Font, src[lineStart:wordEnd], f.dpr)
				if lineEnd > lineStart && candW > maxInnerW {
					break
				}
				lineEnd = wordEnd
				lineW = candW
				cursor = wordEnd
				for cursor < paraEnd && src[cursor] == ' ' {
					cursor++
				}
			}

			f.lines = append(f.lines, textLine{start: lineStart, end: lineEnd, width: lineW})
			wrappedW = max(wrappedW, lineW)

			lineStart = lineEnd
			for lineStart < paraEnd && src[lineStart] == ' ' {
				lineStart++
			}
		}

		if paraEnd == pos && paraEnd < total {
			// Preserve blank lines created by consecutive newlines.
			f.lines = append(f.lines, textLine{start: pos, end: pos, width: 0})
		}

		if paraEnd >= total {
			break
		}
		pos = paraEnd + 1
	}

	count := len(f.lines) - firstLine
	if count == 0 {
		n.FirstLine = -1
		n.LineCount = 0
		n.wrapW = maxInnerW
		return 0, 0
	}

	n.FirstLine = firstLine
	n.LineCount = count
	n.wrapW = maxInnerW
	wrappedH = float32(count)*lineH + float32(max(count-1, 0))*n.LineGap
	n.textW = wrappedW
	n.textH = wrappedH
	return wrappedW, wrappedH
}

func (f *Frame) measure(id int, dpr float64, measurer TextMeasurer) {
	n := &f.nodes[id]
	n.FirstLine = -1
	n.LineCount = 0
	n.wrapW = 0

	sampleText := n.Text
	if sampleText == "" && n.Placeholder != "" {
		sampleText = n.Placeholder
	}
	if sampleText != "" && measurer != nil {
		n.textW, n.textH = measurer.MeasureText(n.Font, sampleText, dpr)
	} else {
		n.textW, n.textH = 0, 0
	}

	if n.Wrap && n.Text != "" && measurer != nil {
		knownW := n.StyleW
		if knownW <= 0 {
			knownW = n.MaxW
		}
		if knownW > 0 {
			innerWrapW := max(knownW-n.PadLeft-n.PadRight, 1)
			f.wrapNodeText(id, innerWrapW)
		}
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

	innerX := x + n.PadLeft
	innerY := y + n.PadTop
	innerW := max(w-n.PadLeft-n.PadRight, 0)
	innerH := max(h-n.PadTop-n.PadBottom, 0)

	if n.Wrap && n.Text != "" && f.measurer != nil && (n.LineCount == 0 || n.wrapW != max(innerW, 1)) {
		f.wrapNodeText(id, max(innerW, 1))
	}

	if n.FirstChild == -1 {
		n.contentH = n.textH
		return
	}

	isRow := n.Dir == DirRow
	availMain := innerH
	availCross := innerW
	if isRow {
		availMain = innerW
		availCross = innerH
	}

	// Pre resolve wrapped child heights inside column containers before allocating flex space.
	if !isRow && f.measurer != nil {
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			cn := &f.nodes[cid]
			if cn.Wrap && cn.Text != "" && cn.StyleH <= 0 {
				var cw float32
				switch {
				case cn.StyleW > 0:
					cw = cn.StyleW
				case cn.FillW || n.Align == AlignStretch:
					cw = availCross
				default:
					cw = cn.intrinsicW
				}
				cw = clampDim(cw, cn.MinW, cn.MaxW)
				innerWrapW := max(cw-cn.PadLeft-cn.PadRight, 1)
				_, wh := f.wrapNodeText(cid, innerWrapW)
				cn.intrinsicH = clampDim(wh+cn.PadTop+cn.PadBottom, cn.MinH, cn.MaxH)
			}
		}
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

	var maxChildH float32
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

		maxChildH = max(maxChildH, ch)
		f.place(cid, cx, cy, cw, ch)
		mainCursor += mainSize + extraGap
	}

	if isRow {
		n.contentH = maxChildH
	} else {
		n.contentH = max(mainCursor-extraGap, 0)
	}

	if n.scrollTarget != nil {
		maxScroll := max(n.contentH-innerH, 0)
		clamped := min(max(*n.scrollTarget, 0), maxScroll)
		if clamped != *n.scrollTarget {
			*n.scrollTarget = clamped
		}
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
		if n.ClickIdx >= 0 || n.DragIdx >= 0 {
			pointerCursor = true
		}
		if n.HasHoverBg || n.ClickIdx >= 0 || n.DragIdx >= 0 {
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

// CursorAt returns the CSS cursor string ("pointer", "text", or "default") at (x, y).
func (f *Frame) CursorAt(x, y float32) string {
	for cur := f.HitTest(x, y); cur != -1; cur = f.nodes[cur].Parent {
		n := &f.nodes[cur]
		if n.KeyIdx >= 0 && n.FocusKey != "" {
			return "text"
		}
		if n.ClickIdx >= 0 || n.DragIdx >= 0 {
			return "pointer"
		}
	}
	return "default"
}

// FocusTargetAt returns the FocusKey of the nearest focusable ancestor at (x, y), or "".
func (f *Frame) FocusTargetAt(x, y float32) string {
	for cur := f.HitTest(x, y); cur != -1; cur = f.nodes[cur].Parent {
		if f.nodes[cur].FocusKey != "" {
			return f.nodes[cur].FocusKey
		}
	}
	return ""
}

// CycleFocus returns the next (or previous when reverse is true) FocusKey in tree order.
func (f *Frame) CycleFocus(reverse bool) string {
	if len(f.nodes) == 0 {
		return ""
	}
	first := ""
	prev := ""
	foundCurrent := false
	for i := range f.nodes {
		k := f.nodes[i].FocusKey
		if k == "" {
			continue
		}
		if first == "" {
			first = k
		}
		if reverse {
			if k == f.focusedKey && prev != "" {
				return prev
			}
			prev = k
		} else {
			if foundCurrent {
				return k
			}
			if k == f.focusedKey {
				foundCurrent = true
			}
		}
	}
	if reverse {
		return prev
	}
	return first
}

// DispatchKey delivers a keyboard key string to the node matching focusKey.
func (f *Frame) DispatchKey(focusKey, key string) bool {
	if focusKey == "" {
		return false
	}
	for i := range f.nodes {
		n := &f.nodes[i]
		if n.FocusKey == focusKey && n.KeyIdx >= 0 && n.KeyIdx < len(f.keys) {
			f.keys[n.KeyIdx](key)
			return true
		}
	}
	return false
}

// StartDrag locates the nearest draggable ancestor at (x, y), fires an initial drag sample,
// and returns the dragging node index.
func (f *Frame) StartDrag(x, y float32) (nodeID int, ok bool) {
	for cur := f.HitTest(x, y); cur != -1; cur = f.nodes[cur].Parent {
		if idx := f.nodes[cur].DragIdx; idx >= 0 && idx < len(f.drags) {
			f.DispatchDrag(cur, x, y)
			return cur, true
		}
	}
	return -1, false
}

// DispatchDrag updates an active drag on nodeID with normalized [0, 1] local coordinates.
func (f *Frame) DispatchDrag(nodeID int, x, y float32) bool {
	if nodeID < 0 || nodeID >= len(f.nodes) {
		return false
	}
	n := &f.nodes[nodeID]
	if n.DragIdx < 0 || n.DragIdx >= len(f.drags) {
		return false
	}
	relX := min(max((x-n.OutX)/max(n.OutW, 1), 0), 1)
	relY := min(max((y-n.OutY)/max(n.OutH, 1), 0), 1)
	f.drags[n.DragIdx](relX, relY)
	return true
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
