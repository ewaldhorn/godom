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

// Layout performs a two pass bottom up measurement and top down box placement across the tree
// and any registered floating overlays.
func (f *Frame) Layout(rootW, rootH float32, dpr float64, measurer TextMeasurer) {
	w := max(rootW, 0)
	h := max(rootH, 0)
	f.viewportW = w
	f.viewportH = h
	f.lines = f.lines[:0]
	f.flexMain = f.flexMain[:0]
	f.flexLocked = f.flexLocked[:0]
	f.measurer = measurer
	f.dpr = dpr
	if f.root >= 0 && f.root < len(f.nodes) {
		f.measure(f.root, dpr, measurer)
		f.place(f.root, 0, 0, w, h)
	}
	for _, oid := range f.overlays {
		if oid < 0 || oid >= len(f.nodes) {
			continue
		}
		f.measure(oid, dpr, measurer)
		on := &f.nodes[oid]
		if on.HasPos {
			ow := on.intrinsicW
			if on.StyleW > 0 {
				ow = on.StyleW
			} else if on.FillW {
				ow = w
			}
			ow = clampDim(ow, on.MinW, on.MaxW)
			if f.subtreeHasWrap(oid) && on.StyleH <= 0 && !on.FillH {
				f.resolveWrappedHeight(oid, ow)
				on = &f.nodes[oid]
			}
			oh := on.intrinsicH
			if on.StyleH > 0 {
				oh = on.StyleH
			} else if on.FillH {
				oh = h
			}
			oh = clampDim(oh, on.MinH, on.MaxH)
			px, py := on.PosX, on.PosY
			if on.ClampViewport {
				px = min(max(px, 4), max(w-ow-4, 4))
				py = min(max(py, 4), max(h-oh-4, 4))
			}
			f.place(oid, px, py, ow, oh)
		} else {
			f.place(oid, 0, 0, w, h)
		}
	}
}

func (f *Frame) wrapNodeText(id int, maxInnerW float32) (wrappedW, wrappedH float32) {
	n := &f.nodes[id]
	if n.LineCount > 0 && n.wrapW == maxInnerW {
		return n.textW, n.textH
	}
	src := n.Text
	if src == "" {
		n.FirstLine = -1
		n.LineCount = 0
		n.wrapW = maxInnerW
		n.textW = 0
		n.textH = 0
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
		paraEnd := pos
		for paraEnd < total && src[paraEnd] != '\n' {
			paraEnd++
		}
		lineEndTrim := paraEnd
		if lineEndTrim > pos && src[lineEndTrim-1] == '\r' {
			lineEndTrim--
		}

		if lineEndTrim == pos {
			if paraEnd < total || pos > 0 {
				f.lines = append(f.lines, textLine{start: pos, end: pos, width: 0})
			}
		} else {
			lineStart := pos
			firstInPara := true
			for lineStart < lineEndTrim {
				if !firstInPara {
					for lineStart < lineEndTrim && src[lineStart] == ' ' {
						lineStart++
					}
					if lineStart >= lineEndTrim {
						break
					}
				}
				firstInPara = false

				lineEnd := lineStart
				var lineW float32
				cursor := lineStart
				for cursor < lineEndTrim {
					wordEnd := cursor
					for wordEnd < lineEndTrim && src[wordEnd] == ' ' {
						wordEnd++
					}
					for wordEnd < lineEndTrim && src[wordEnd] != ' ' {
						wordEnd++
					}
					candW, _ := f.measurer.MeasureText(n.Font, src[lineStart:wordEnd], f.dpr)
					if lineEnd > lineStart && candW > maxInnerW {
						break
					}
					lineEnd = wordEnd
					lineW = candW
					cursor = wordEnd
				}

				f.lines = append(f.lines, textLine{start: lineStart, end: lineEnd, width: lineW})
				wrappedW = max(wrappedW, lineW)

				lineStart = lineEnd
				for lineStart < lineEndTrim && src[lineStart] == ' ' {
					lineStart++
				}
			}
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

func (f *Frame) subtreeHasWrap(id int) bool {
	n := &f.nodes[id]
	if (n.Wrap && n.Text != "") || (n.Dir == DirRow && n.FlexWrap) {
		return true
	}
	for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
		if f.subtreeHasWrap(cid) {
			return true
		}
	}
	return false
}

func (f *Frame) resolveWrappedHeight(id int, availW float32) float32 {
	n := &f.nodes[id]
	if n.Wrap && n.Text != "" && f.measurer != nil {
		innerWrapW := max(availW-n.PadLeft-n.PadRight, 1)
		ww, wh := f.wrapNodeText(id, innerWrapW)
		if n.StyleW <= 0 && n.FirstChild == -1 {
			n.intrinsicW = clampDim(ww+n.PadLeft+n.PadRight, n.MinW, n.MaxW)
		}
		if n.StyleH <= 0 && n.FirstChild == -1 {
			n.intrinsicH = clampDim(wh+n.PadTop+n.PadBottom, n.MinH, n.MaxH)
		}
	}
	if n.FirstChild == -1 {
		return n.intrinsicH
	}

	innerW := max(availW-n.PadLeft-n.PadRight, 0)
	var childrenH float32
	childCount := 0

	if n.Dir == DirCol {
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			cn := &f.nodes[cid]
			childCount++
			var cw float32
			switch {
			case cn.StyleW > 0:
				cw = cn.StyleW
			case cn.FillW || n.Align == AlignStretch:
				cw = innerW
			case f.subtreeHasWrap(cid):
				cw = min(cn.intrinsicW, innerW)
			default:
				cw = cn.intrinsicW
			}
			cw = clampDim(cw, cn.MinW, cn.MaxW)
			childrenH += f.resolveWrappedHeight(cid, cw)
		}
		if childCount > 1 && n.Gap > 0 {
			childrenH += float32(childCount-1) * n.Gap
		}
	} else if n.FlexWrap {
		var lineW, lineH, totalH float32
		lineItems := 0
		numLines := 0
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			cn := &f.nodes[cid]
			cw := clampDim(cn.intrinsicW, cn.MinW, cn.MaxW)
			if cn.StyleW <= 0 && innerW > 0 && cw > innerW && f.subtreeHasWrap(cid) {
				cw = clampDim(innerW, cn.MinW, cn.MaxW)
			}
			ch := f.resolveWrappedHeight(cid, cw)
			if lineItems > 0 && lineW+n.Gap+cw > innerW {
				if numLines > 0 {
					totalH += n.Gap
				}
				totalH += lineH
				numLines++
				lineW = cw
				lineH = ch
				lineItems = 1
			} else {
				if lineItems > 0 {
					lineW += n.Gap
				}
				lineW += cw
				lineH = max(lineH, ch)
				lineItems++
			}
		}
		if lineItems > 0 {
			if numLines > 0 {
				totalH += n.Gap
			}
			totalH += lineH
		}
		childrenH = totalH
	} else {
		var fixedRowW, totalGrow float32
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			cn := &f.nodes[cid]
			childCount++
			g := f.childGrow(cn, true)
			if g > 0 {
				totalGrow += g
			} else {
				fixedRowW += cn.intrinsicW
			}
		}
		if childCount > 1 && n.Gap > 0 {
			fixedRowW += float32(childCount-1) * n.Gap
		}
		rowRem := max(innerW-fixedRowW, 0)
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			cn := &f.nodes[cid]
			g := f.childGrow(cn, true)
			var cw float32
			if g > 0 && totalGrow > 0 {
				cw = rowRem * (g / totalGrow)
			} else {
				cw = cn.intrinsicW
			}
			cw = clampDim(cw, cn.MinW, cn.MaxW)
			childrenH = max(childrenH, f.resolveWrappedHeight(cid, cw))
		}
	}

	if n.StyleH <= 0 {
		h := max(n.textH, childrenH) + n.PadTop + n.PadBottom
		n.intrinsicH = clampDim(h, n.MinH, n.MaxH)
	}
	return n.intrinsicH
}

func (f *Frame) offsetSubtreeY(id int, delta float32) {
	n := &f.nodes[id]
	n.OutY += delta
	for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
		f.offsetSubtreeY(cid, delta)
	}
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
	if isRow && n.FlexWrap {
		f.placeWrappedRow(id, innerX, innerY, innerW, innerH)
		return
	}

	// Pre resolve wrapped child heights across nested containers before allocating flex space.
	if !isRow {
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			cn := &f.nodes[cid]
			if cn.StyleH > 0 {
				continue
			}
			if f.subtreeHasWrap(cid) {
				var cw float32
				switch {
				case cn.StyleW > 0:
					cw = cn.StyleW
				case cn.FillW || n.Align == AlignStretch:
					cw = availCross
				default:
					cw = min(cn.intrinsicW, availCross)
				}
				cw = clampDim(cw, cn.MinW, cn.MaxW)
				f.resolveWrappedHeight(cid, cw)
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
	flexBase := len(f.flexMain)
	for i := 0; i < childCount; i++ {
		f.flexMain = append(f.flexMain, 0)
		f.flexLocked = append(f.flexLocked, false)
	}
	mainSizes := f.flexMain[flexBase : flexBase+childCount]
	locked := f.flexLocked[flexBase : flexBase+childCount]

	remAfterGrow := rem
	if totalGrow > 0 {
		// Solve flex grow with freeze on Min/Max clamping so slack redistributes cleanly.
		remFlex := rem
		remWeight := totalGrow
		for {
			clampedAny := false
			i := 0
			for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
				if locked[i] {
					i++
					continue
				}
				cn := &f.nodes[cid]
				g := f.childGrow(cn, isRow)
				if g <= 0 {
					var base float32
					if isRow {
						base = clampDim(cn.intrinsicW, cn.MinW, cn.MaxW)
					} else {
						base = clampDim(cn.intrinsicH, cn.MinH, cn.MaxH)
					}
					mainSizes[i] = base
					locked[i] = true
					i++
					continue
				}
				raw := remFlex * (g / remWeight)
				var clamped float32
				if isRow {
					clamped = clampDim(raw, cn.MinW, cn.MaxW)
				} else {
					clamped = clampDim(raw, cn.MinH, cn.MaxH)
				}
				if clamped != raw {
					mainSizes[i] = clamped
					locked[i] = true
					remFlex = max(remFlex-clamped, 0)
					remWeight = max(remWeight-g, 0)
					clampedAny = true
					break
				}
				i++
			}
			if !clampedAny || remWeight <= 0 {
				break
			}
		}
		usedFlex := float32(0)
		i := 0
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			cn := &f.nodes[cid]
			g := f.childGrow(cn, isRow)
			if g > 0 {
				if !locked[i] {
					raw := float32(0)
					if remWeight > 0 {
						raw = remFlex * (g / remWeight)
					}
					if isRow {
						mainSizes[i] = clampDim(raw, cn.MinW, cn.MaxW)
					} else {
						mainSizes[i] = clampDim(raw, cn.MinH, cn.MaxH)
					}
				}
				usedFlex += mainSizes[i]
			}
			i++
		}
		remAfterGrow = max(rem-usedFlex, 0)
	} else {
		i := 0
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			cn := &f.nodes[cid]
			if isRow {
				mainSizes[i] = clampDim(cn.intrinsicW, cn.MinW, cn.MaxW)
			} else {
				mainSizes[i] = clampDim(cn.intrinsicH, cn.MinH, cn.MaxH)
			}
			i++
		}
	}

	var mainCursor float32
	extraGap := baseGap
	if remAfterGrow > 0 {
		switch n.Justify {
		case JustifyCenter:
			mainCursor = remAfterGrow * 0.5
		case JustifyEnd:
			mainCursor = remAfterGrow
		case JustifySpaceBetween:
			if childCount > 1 {
				extraGap = baseGap + remAfterGrow/float32(childCount-1)
			}
		}
	}
	startCursor := mainCursor

	scrollY := float32(0)
	if n.Clip {
		scrollY = n.ScrollY
	}

	var maxChildH float32
	i := 0
	for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
		cn := &f.nodes[cid]
		mainSize := mainSizes[i]
		i++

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
			case f.subtreeHasWrap(cid):
				crossSize = min(cn.intrinsicW, availCross)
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

	f.flexMain = f.flexMain[:flexBase]
	f.flexLocked = f.flexLocked[:flexBase]

	if isRow {
		n.contentH = maxChildH
	} else {
		n.contentH = max(mainCursor-startCursor-extraGap, 0)
	}
	f.clampScroll(id, innerH, scrollY)
}

func (f *Frame) clampScroll(id int, innerH, prevScrollY float32) {
	n := &f.nodes[id]
	if n.scrollTarget == nil {
		return
	}
	maxScroll := max(n.contentH-innerH, 0)
	clamped := min(max(*n.scrollTarget, 0), maxScroll)
	*n.scrollTarget = clamped
	n.ScrollY = clamped
	if n.Clip && clamped != prevScrollY {
		delta := prevScrollY - clamped
		for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
			f.offsetSubtreeY(cid, delta)
		}
	}
}

func (f *Frame) wrappedRowChildSize(cid int, innerW float32) (cw, ch float32) {
	cn := &f.nodes[cid]
	cw = clampDim(cn.intrinsicW, cn.MinW, cn.MaxW)
	if cn.StyleW <= 0 && innerW > 0 && cw > innerW && f.subtreeHasWrap(cid) {
		cw = clampDim(innerW, cn.MinW, cn.MaxW)
		f.resolveWrappedHeight(cid, cw)
		cn = &f.nodes[cid]
	}
	ch = cn.intrinsicH
	if cn.StyleH > 0 {
		ch = cn.StyleH
	}
	ch = clampDim(ch, cn.MinH, cn.MaxH)
	return cw, ch
}

func (f *Frame) placeWrappedRow(id int, innerX, innerY, innerW, innerH float32) {
	n := &f.nodes[id]
	scrollY := float32(0)
	if n.Clip {
		scrollY = n.ScrollY
	}

	var lineY float32
	for lineStart := n.FirstChild; lineStart != -1; {
		lineEnd := -1
		var lineRawW, lineFixedW, lineGrow, lineH float32
		lineItems := 0

		for cid := lineStart; cid != -1; cid = f.nodes[cid].NextSibling {
			cn := &f.nodes[cid]
			cw, ch := f.wrappedRowChildSize(cid, innerW)
			if lineItems > 0 && lineRawW+n.Gap+cw > innerW {
				lineEnd = cid
				break
			}
			if lineItems > 0 {
				lineRawW += n.Gap
			}
			lineRawW += cw
			g := f.childGrow(cn, true)
			if g > 0 {
				lineGrow += g
			} else {
				lineFixedW += cw
			}
			lineH = max(lineH, ch)
			lineItems++
			lineEnd = cn.NextSibling
		}

		fixedTotal := lineFixedW + float32(max(lineItems-1, 0))*n.Gap
		rem := max(innerW-fixedTotal, 0)
		var usedGrow float32
		if lineGrow > 0 && rem > 0 {
			for cid := lineStart; cid != lineEnd; cid = f.nodes[cid].NextSibling {
				cn := &f.nodes[cid]
				if g := f.childGrow(cn, true); g > 0 {
					usedGrow += clampDim(rem*(g/lineGrow), cn.MinW, cn.MaxW)
				}
			}
		}
		remAfterGrow := max(rem-usedGrow, 0)

		var cursor float32
		itemGap := n.Gap
		if remAfterGrow > 0 {
			switch n.Justify {
			case JustifyCenter:
				cursor = remAfterGrow * 0.5
			case JustifyEnd:
				cursor = remAfterGrow
			case JustifySpaceBetween:
				if lineItems > 1 {
					itemGap = n.Gap + remAfterGrow/float32(lineItems-1)
				}
			}
		}

		for cid := lineStart; cid != lineEnd; cid = f.nodes[cid].NextSibling {
			cn := &f.nodes[cid]
			cw, ch := f.wrappedRowChildSize(cid, innerW)
			if g := f.childGrow(cn, true); g > 0 {
				raw := float32(0)
				if lineGrow > 0 && rem > 0 {
					raw = rem * (g / lineGrow)
				}
				cw = clampDim(raw, cn.MinW, cn.MaxW)
			}
			if cn.StyleH <= 0 && (cn.FillH || n.Align == AlignStretch) {
				ch = clampDim(lineH, cn.MinH, cn.MaxH)
			}
			var crossOff float32
			switch n.Align {
			case AlignCenter:
				crossOff = (lineH - ch) * 0.5
			case AlignEnd:
				crossOff = lineH - ch
			}
			f.place(cid, innerX+cursor, innerY+lineY+crossOff-scrollY, cw, ch)
			cursor += cw + itemGap
		}

		lineY += lineH + n.Gap
		lineStart = lineEnd
	}

	n.contentH = max(lineY-n.Gap, 0)
	f.clampScroll(id, innerH, scrollY)
}

// HitTest returns the topmost visible node index containing logical CSS coordinate (x, y), or -1.
// Overlays are tested in reverse registration order ahead of the main tree.
func (f *Frame) HitTest(x, y float32) int {
	for i := len(f.overlays) - 1; i >= 0; i-- {
		oid := f.overlays[i]
		if oid >= 0 && oid < len(f.nodes) {
			if hit := f.hitTestNode(oid, x, y); hit != -1 {
				return hit
			}
		}
	}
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
	for cid := n.LastChild; cid != -1; cid = f.nodes[cid].PrevSibling {
		if hit := f.hitTestNode(cid, x, y); hit != -1 {
			return hit
		}
	}
	if inside {
		return id
	}
	return -1
}

// UpdateHover updates Hovered flags along the ancestor chain at (x, y), dispatches pointer
// move and leave callbacks, and reports whether visuals changed and whether a pointer cursor
// should be displayed.
func (f *Frame) UpdateHover(x, y float32) (changed bool, pointerCursor bool) {
	if cap(f.prevHover) < len(f.nodes) {
		f.prevHover = make([]bool, len(f.nodes))
	}
	f.prevHover = f.prevHover[:len(f.nodes)]
	for i := range f.nodes {
		f.prevHover[i] = f.nodes[i].Hovered
		f.nodes[i].Hovered = false
	}

	hit := f.HitTest(x, y)
	activeHover := -1
	for cur := hit; cur != -1; cur = f.nodes[cur].Parent {
		n := &f.nodes[cur]
		if n.ClickIdx >= 0 || n.ClickAtIdx >= 0 || n.DragIdx >= 0 {
			pointerCursor = true
		}
		if n.HasHoverBg || n.ClickIdx >= 0 || n.ClickAtIdx >= 0 || n.DragIdx >= 0 || n.MoveIdx >= 0 || n.LeaveIdx >= 0 {
			n.Hovered = true
			if activeHover == -1 {
				activeHover = cur
			}
		}
	}

	callbackFired := false
	for i := range f.nodes {
		n := &f.nodes[i]
		if f.prevHover[i] && !n.Hovered && n.LeaveIdx >= 0 && n.LeaveIdx < len(f.leaves) {
			f.leaves[n.LeaveIdx]()
			callbackFired = true
		}
	}
	for cur := hit; cur != -1; cur = f.nodes[cur].Parent {
		n := &f.nodes[cur]
		if n.MoveIdx >= 0 && n.MoveIdx < len(f.moves) {
			f.moves[n.MoveIdx](x-n.OutX, y-n.OutY)
			callbackFired = true
		}
	}

	changed = activeHover != f.lastHoverID || callbackFired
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
		if n.ClickIdx >= 0 || n.ClickAtIdx >= 0 || n.DragIdx >= 0 {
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

func (f *Frame) walkTreePreorder(id int, fn func(id int, n *Node) bool) bool {
	if id < 0 || id >= len(f.nodes) {
		return false
	}
	n := &f.nodes[id]
	if fn(id, n) {
		return true
	}
	for cid := n.FirstChild; cid != -1; cid = f.nodes[cid].NextSibling {
		if f.walkTreePreorder(cid, fn) {
			return true
		}
	}
	return false
}

// CycleFocus returns the next (or previous when reverse is true) FocusKey in tree order.
func (f *Frame) CycleFocus(reverse bool) string {
	first := ""
	prev := ""
	foundCurrent := false
	result := ""
	visit := func(_ int, n *Node) bool {
		k := n.FocusKey
		if k == "" {
			return false
		}
		if first == "" {
			first = k
		}
		if reverse {
			if k == f.focusedKey && prev != "" {
				result = prev
				return true
			}
			prev = k
		} else {
			if foundCurrent {
				result = k
				return true
			}
			if k == f.focusedKey {
				foundCurrent = true
			}
		}
		return false
	}
	done := false
	if f.root >= 0 && f.root < len(f.nodes) {
		done = f.walkTreePreorder(f.root, visit)
	}
	if !done {
		for _, oid := range f.overlays {
			if f.walkTreePreorder(oid, visit) {
				break
			}
		}
	}
	if result != "" {
		return result
	}
	if reverse {
		return prev
	}
	return first
}

// DispatchKey delivers a keyboard key string to the node matching focusKey in tree order.
func (f *Frame) DispatchKey(focusKey, key string) bool {
	if focusKey == "" {
		return false
	}
	handled := false
	visit := func(_ int, n *Node) bool {
		if n.FocusKey == focusKey && n.KeyIdx >= 0 && n.KeyIdx < len(f.keys) {
			f.keys[n.KeyIdx](key)
			handled = true
			return true
		}
		return false
	}
	if f.root >= 0 && f.root < len(f.nodes) {
		if f.walkTreePreorder(f.root, visit) {
			return handled
		}
	}
	for _, oid := range f.overlays {
		if f.walkTreePreorder(oid, visit) {
			return handled
		}
	}
	return handled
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

// DispatchClick invokes the nearest click or positional click handler along the ancestor chain at (x, y).
func (f *Frame) DispatchClick(x, y float32) bool {
	for cur := f.HitTest(x, y); cur != -1; cur = f.nodes[cur].Parent {
		n := &f.nodes[cur]
		fired := false
		if idx := n.ClickIdx; idx >= 0 && idx < len(f.clicks) {
			f.clicks[idx]()
			fired = true
		}
		if idx := n.ClickAtIdx; idx >= 0 && idx < len(f.clicksAt) {
			f.clicksAt[idx](x-n.OutX, y-n.OutY)
			fired = true
		}
		if fired {
			return true
		}
	}
	return false
}

// DispatchWheel invokes the nearest wheel handler along the ancestor chain at (x, y).
// If a BindScroll container is already at its scroll boundary and does not change offset,
// bubbling continues to ancestor scrollable containers.
func (f *Frame) DispatchWheel(x, y, deltaY float32) bool {
	for cur := f.HitTest(x, y); cur != -1; cur = f.nodes[cur].Parent {
		n := &f.nodes[cur]
		if idx := n.WheelIdx; idx >= 0 && idx < len(f.wheels) {
			if n.scrollTarget != nil {
				before := *n.scrollTarget
				f.wheels[idx](deltaY)
				if *n.scrollTarget != before {
					return true
				}
				continue
			}
			f.wheels[idx](deltaY)
			return true
		}
	}
	return false
}

// HasScrollTargetAt reports whether any ancestor of the hit node at (x, y) handles wheel or pan scroll.
func (f *Frame) HasScrollTargetAt(x, y float32) bool {
	for cur := f.HitTest(x, y); cur != -1; cur = f.nodes[cur].Parent {
		if f.nodes[cur].WheelIdx >= 0 {
			return true
		}
	}
	return false
}

// IsTextInputKey reports whether key identifies an active single line text input node in the frame.
func (f *Frame) IsTextInputKey(key string) bool {
	if key == "" {
		return false
	}
	found := false
	visit := func(_ int, n *Node) bool {
		if n.FocusKey == key && n.ShowCaret && n.KeyIdx >= 0 {
			found = true
			return true
		}
		return false
	}
	if f.root >= 0 && f.root < len(f.nodes) {
		if f.walkTreePreorder(f.root, visit) {
			return found
		}
	}
	for _, oid := range f.overlays {
		if f.walkTreePreorder(oid, visit) {
			return found
		}
	}
	return found
}
