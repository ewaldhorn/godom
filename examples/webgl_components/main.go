package main

import (
	"fmt"
	"math"
	"strconv"

	"github.com/ewaldhorn/godom/dom"
	"github.com/ewaldhorn/godom/html"
	"github.com/ewaldhorn/godom/ui"
	"github.com/ewaldhorn/godom/ui/components"
)

// RingMeter is an example custom component implementing ui.Component via OnPaint, DrawLine, and OnClickAt.
type RingMeter struct {
	Label    string
	Value    float32 // [0, 1]
	Size     float32
	OnChange func(val float32)
}

func (m *RingMeter) Render(f *ui.Frame) ui.View {
	th := f.Theme()
	val := min(max(m.Value, 0), 1)
	sz := m.Size
	if sz <= 0 {
		sz = 128
	}

	view := f.Div().Size(sz, sz).OnPaint(func(ctx ui.PaintContext) {
		cx := ctx.W * 0.5
		cy := ctx.H * 0.5
		rad := min(cx, cy) - 10
		const segs = 28
		startAngle := float64(math.Pi * 0.75)
		sweepAngle := float64(math.Pi * 1.5)

		for i := range segs {
			a0 := startAngle + (sweepAngle*float64(i))/segs
			a1 := startAngle + (sweepAngle*float64(i+1))/segs
			x1 := cx + float32(math.Cos(a0))*rad
			y1 := cy + float32(math.Sin(a0))*rad
			x2 := cx + float32(math.Cos(a1))*rad
			y2 := cy + float32(math.Sin(a1))*rad
			ctx.DrawLine(x1, y1, x2, y2, 7, th.SurfaceAlt)
		}

		activeSegs := int(float32(segs)*val + 0.5)
		for i := range activeSegs {
			a0 := startAngle + (sweepAngle*float64(i))/segs
			a1 := startAngle + (sweepAngle*float64(i+1))/segs
			x1 := cx + float32(math.Cos(a0))*rad
			y1 := cy + float32(math.Sin(a0))*rad
			x2 := cx + float32(math.Cos(a1))*rad
			y2 := cy + float32(math.Sin(a1))*rad
			ctx.DrawLine(x1, y1, x2, y2, 7, th.Accent)
		}

		pct := strconv.Itoa(int(val*100+0.5)) + "%"
		pw, ph := ctx.MeasureText("700 20px sans-serif", pct)
		ctx.DrawText("700 20px sans-serif", pct, cx-pw*0.5, cy-ph*0.65, th.Text)

		if m.Label != "" {
			lw, _ := ctx.MeasureText(th.FontSmall, m.Label)
			ctx.DrawText(th.FontSmall, m.Label, cx-lw*0.5, cy+ph*0.45, th.TextMuted)
		}
	})
	if m.OnChange != nil {
		view.OnClickAt(func(lx, _ float32) {
			next := min(max(lx/sz, 0.05), 1.0)
			m.OnChange(next)
		})
	}
	return view
}

func main() {
	dom.Init()
	parent := dom.GetElementByID("app")
	canvas := dom.CreateElement("canvas")
	dom.AddElementTo(parent, canvas)

	w, h, _ := dom.CanvasResizeToDisplaySize(canvas)
	if w <= 0 || h <= 0 {
		canvas.Set("width", 1040)
		canvas.Set("height", 700)
	}

	activeTab := 0
	darkMode := true
	autoAlerts := true
	loadFactor := float32(0.72)
	filterText := ""
	statusMsg := "Click chart points, toggle themes, or open overlays."
	scrollY := float32(0)

	var lineChart *components.LineChart
	lineChart = components.NewLineChart(
		"Throughput (req/s)",
		[]float32{42, 58, 51, 74, 89, 83, 108, 121, 114, 136},
		[]string{"T1", "T2", "T3", "T4", "T5", "T6", "T7", "T8", "T9", "T10"},
	)
	lineChart.Height = 210
	lineChart.SelectedIdx = 7
	lineChart.OnSelect = func(idx int) {
		statusMsg = fmt.Sprintf("Selected throughput sample %s (%0.f req/s)", lineChart.Labels[idx], lineChart.Series[idx])
	}

	var barChart *components.BarChart
	barChart = components.NewBarChart(
		"Latency Buckets (ms)",
		[]float32{18, 34, 62, 45, 29, 14},
		[]string{"5ms", "10ms", "25ms", "50ms", "100ms", "250ms"},
	)
	barChart.Height = 210
	barChart.SelectedIdx = 2
	barChart.OnSelect = func(idx int) {
		statusMsg = fmt.Sprintf("Inspected %s bucket (%0.f requests)", barChart.Labels[idx], barChart.Values[idx])
	}

	var regionSelect *components.Select
	regionSelect = &components.Select{
		Key:      "region",
		Label:    "Cluster Region",
		Options:  []string{"North Edge", "Central Core", "South Mesh", "Pacific Relay"},
		Selected: 1,
		Width:    210,
		OnChange: func(idx int) {
			statusMsg = "Switched region filter to " + regionSelect.Options[idx]
		},
	}

	modal := &components.Modal{
		Title: "Component Diagnostics",
		Width: 440,
		OnClose: func() {
			statusMsg = "Closed diagnostics dialog."
		},
	}

	meter := &RingMeter{
		Label: "GPU Load",
		Value: loadFactor,
		Size:  128,
		OnChange: func(v float32) {
			loadFactor = v
			statusMsg = fmt.Sprintf("Adjusted GPU Load meter to %d%%", int(v*100+0.5))
		},
	}

	var app *ui.App
	var err error
	app, err = ui.NewApp(canvas, func(f *ui.Frame) {
		th := f.Theme()
		meter.Value = loadFactor
		compact := f.Breakpoint() == ui.BreakpointCompact
		narrow := f.ViewportW() > 0 && f.ViewportW() < 760

		themeBtnLabel := "Light Theme"
		if !darkMode {
			themeBtnLabel = "Dark Theme"
		}

		headerPadX, headerPadY := float32(18), float32(12)
		rootPad := float32(18)
		if compact {
			headerPadX, headerPadY = 12, 10
			rootPad = 10
		}

		header := f.Div().Row().FlexWrap().AlignCenter().PadXY(headerPadX, headerPadY).Gap(10).
			Bg(th.Surface).Border(1, th.Border).Radius(th.Radius).Shadow(0, 4, 12, th.Shadow).
			Children(
				f.Text("Godom UI Components").Font("700 18px sans-serif").Color(th.Text),
				components.Badge(f, "WebGL2", th.Accent),
			)
		if !narrow {
			header.Child(f.Spacer())
		}
		header.Children(
			components.Tabs(f, []string{"Overview", "Controls"}, &activeTab),
			components.Button(f, themeBtnLabel, components.VariantSecondary, func() {
				darkMode = !darkMode
				if darkMode {
					app.SetTheme(ui.DarkTheme())
				} else {
					app.SetTheme(ui.LightTheme())
				}
			}),
			components.Button(f, "Inspect", components.VariantPrimary, func() {
				modal.Open = true
			}),
		)

		statusBar := f.Div().Row().AlignCenter().PadXY(14, 7).Gap(10).
			Bg(th.Surface).Border(1, th.Border).Radius(max(th.Radius-2, 4)).
			Children(
				components.Badge(f, "Status", th.Success),
				f.Text(statusMsg).Font(th.FontSmall).Color(th.TextMuted),
			)

		var body ui.View
		if activeTab == 0 {
			statsRow := f.Div().Gap(12)
			if !compact {
				statsRow.Row()
			}
			statsRow.Children(
				components.StatCard(f, "Batched Quads", strconv.Itoa(app.LastQuadCount()), "Single draw call", th.Accent),
				components.StatCard(f, "GL Commands", strconv.Itoa(app.LastOpCount()), "Flushed once per frame", th.Success),
				components.StatCard(f, "Cached Glyphs", strconv.Itoa(app.AtlasCount()), "Canvas2D atlas entries", th.Warning),
			)

			chartsRow := f.Div().Gap(14)
			if !narrow {
				chartsRow.Row().Children(
					f.Div().Grow(1).Child(f.Mount(lineChart)),
					f.Div().Grow(1).Child(f.Mount(barChart)),
				)
			} else {
				chartsRow.Children(
					f.Div().FillW().Child(f.Mount(lineChart)),
					f.Div().FillW().Child(f.Mount(barChart)),
				)
			}

			meterDetails := f.Div().Gap(10).Children(
				f.Text("GPU Utilization ("+strconv.Itoa(int(loadFactor*100+0.5))+"%)").Font(th.FontBold).Color(th.Text),
				components.ProgressBar(f, loadFactor, th.Accent),
				f.Slider(&loadFactor, 0.05, 1.0, th.Accent),
				f.Text("RingMeter above is defined in main.go using ui.Component and OnPaint line strokes.").Font(th.FontSmall).Color(th.TextMuted).Wrap(),
			)
			meterLayout := f.Div().AlignCenter().Gap(18)
			if !compact {
				meterLayout.Row()
				meterDetails.Grow(1)
			} else {
				meterDetails.FillW()
			}
			meterLayout.Children(f.Mount(meter), meterDetails)
			meterCard := components.Card(f, "Custom Component + Progress", meterLayout)

			body = f.Div().Grow(1).Gap(14).BindScroll(&scrollY).PadTRBL(0, 12, 0, 0).
				Children(statsRow, chartsRow, meterCard)
		} else {
			formRow := f.Div().Gap(16)
			if !compact {
				formRow.Row().AlignEnd().Children(
					f.Div().Grow(1).Child(components.InputField(f, "filter", "Filter Endpoint", &filterText, "Type endpoint prefix...", func(s string) {
						statusMsg = "Submitted filter: " + s
					})),
					f.Mount(regionSelect),
				)
			} else {
				formRow.Children(
					components.InputField(f, "filter", "Filter Endpoint", &filterText, "Type endpoint prefix...", func(s string) {
						statusMsg = "Submitted filter: " + s
					}),
					f.Mount(regionSelect),
				)
			}

			controlsCard := components.Card(f, "Buttons & Form Controls",
				f.Div().Row().FlexWrap().Gap(8).Children(
					components.Button(f, "Primary Action", components.VariantPrimary, func() {
						statusMsg = "Clicked Primary button"
					}),
					components.Button(f, "Secondary", components.VariantSecondary, func() {
						statusMsg = "Clicked Secondary button"
					}),
					components.Button(f, "Ghost", components.VariantGhost, func() {
						statusMsg = "Clicked Ghost button"
					}),
					components.Button(f, "Reset", components.VariantDanger, func() {
						filterText = ""
						autoAlerts = true
						loadFactor = 0.72
						statusMsg = "Reset control values"
					}),
				),
				components.Divider(f),
				formRow,
				components.Checkbox(f, "Enable automated alert thresholds", &autoAlerts, func(v bool) {
					if v {
						statusMsg = "Alerts enabled"
					} else {
						statusMsg = "Alerts muted"
					}
				}),
			)

			customGuide := components.Card(f, "Authoring Your Own Components",
				f.Text("Any Go struct with Render(*ui.Frame) ui.View acts as a component, or return ui.View from a helper function.").Font(th.FontBody).Color(th.Text).Wrap(),
				f.Text("Use f.Theme() for colors and typography, OnPaint for custom shapes and ModeLine graphs, OnPointerMove/OnClickAt for local input, and f.Overlay for dropdowns or dialogs.").Font(th.FontSmall).Color(th.TextMuted).Wrap(),
			)

			body = f.Div().Grow(1).Gap(14).BindScroll(&scrollY).PadTRBL(0, 12, 0, 0).
				Children(controlsCard, customGuide)
		}

		modal.Render(f,
			f.Text("Rendered Frames: "+strconv.Itoa(app.RenderedFrames())).Font(th.FontBody).Color(th.Text),
			f.Text("Active Region: "+regionSelect.Options[regionSelect.Selected]).Font(th.FontBody).Color(th.Text),
			f.Text("Selected Chart Point: #"+strconv.Itoa(lineChart.SelectedIdx+1)).Font(th.FontBody).Color(th.TextMuted),
			f.Div().Row().Justify(ui.JustifyEnd).Child(
				components.Button(f, "Done", components.VariantPrimary, func() {
					modal.Open = false
				}),
			),
		)

		f.Div().Fill().Pad(rootPad).Gap(12).Children(header, statusBar, body)
	})
	if err != nil {
		dom.Log("ui.NewApp failed:", err.Error())
		html.P().Text("WebGL2 UI initialization failed: "+err.Error()).
			Attr("style", "color:#f87171;padding:24px;font:16px sans-serif").
			AppendTo(parent)
		select {}
	}

	app.Start()
	select {}
}
