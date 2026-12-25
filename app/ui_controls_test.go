package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hehehai/VoxtMini/internal/i18n"
)

func ctrlPixelAt(img *image.RGBA, x, y int) color.RGBA {
	b := img.Bounds()
	if x < b.Min.X {
		x = b.Min.X
	}
	if x >= b.Max.X {
		x = b.Max.X - 1
	}
	if y < b.Min.Y {
		y = b.Min.Y
	}
	if y >= b.Max.Y {
		y = b.Max.Y - 1
	}
	return img.RGBAAt(x, y)
}

func ctrlColorDiff(a, b color.RGBA) int {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B))
}

// assertRoundedControl verifies on the rendered RGBA image that the control at
// rect r has a ~10px (radiusControl) corner rather than MyGo's hardcoded 6px:
//   - For R=6, the arc vertex sits at 6*(1-1/sqrt(2)) ≈ 1.76px, so (2,2) is
//     already inside the control's border/fill.
//   - For R=10, the arc vertex sits at 10*(1-1/sqrt(2)) ≈ 2.93px, so (2,2)
//     remains outside (matching the surrounding background), while the top
//     straight edge at (r.X+14, r.Y..r.Y+3) is visibly painted.
func assertRoundedControl(t *testing.T, img *image.RGBA, name string, r ui.Rect) {
	t.Helper()
	if r.W < 24 || r.H < 20 {
		t.Fatalf("%s: unexpected bounds %+v", name, r)
	}
	x0, y0 := int(r.X+0.5), int(r.Y+0.5)
	bg := ctrlPixelAt(img, x0, y0)
	corner := ctrlPixelAt(img, x0+2, y0+2)
	if d := ctrlColorDiff(corner, bg); d > 12 {
		t.Errorf("%s at %+v: pixel (2,2)=%v differs from corner bg=%v (diff=%d); expected radiusControl (10px), looks like hardcoded 6px",
			name, r, corner, bg, d)
	}
	edgePainted := false
	for dy := 0; dy <= 3; dy++ {
		if ctrlColorDiff(ctrlPixelAt(img, x0+14, y0+dy), bg) > 12 {
			edgePainted = true
			break
		}
	}
	if !edgePainted {
		t.Errorf("%s at %+v: top edge (14,0..3) matches bg=%v; control border/fill not visible at bounds", name, r, bg)
	}
}

// assertRoundedSegment verifies an inner segment of a segmented control has a
// concentric ~8px corner (nestedRadius(radiusControl, 2)) rather than MyGo's
// hardcoded 4px segment corner:
//   - For R=4, the arc vertex sits at 4*(1-1/sqrt(2)) ≈ 1.17px, so (2,2) is
//     solidly inside the active segment's face.
//   - For R=8, the arc vertex sits at 8*(1-1/sqrt(2)) ≈ 2.34px, so (1,1) is
//     outside the segment (showing the track surface rather than the active
//     segment's interior at (12,2)), and (2,2) has not reached the full face.
func assertRoundedSegment(t *testing.T, img *image.RGBA, name string, r ui.Rect) {
	t.Helper()
	if r.W < 20 || r.H < 16 {
		t.Fatalf("%s: unexpected segment bounds %+v", name, r)
	}
	x0, y0 := int(r.X+0.5), int(r.Y+0.5)
	fill := ctrlPixelAt(img, x0+12, y0+2)
	corner11 := ctrlPixelAt(img, x0+1, y0+1)
	if d := ctrlColorDiff(corner11, fill); d <= 18 {
		t.Errorf("%s at %+v: pixel (1,1)=%v is too close to active face=%v (diff=%d); expected concentric 8px segment radius, looks like hardcoded 4px",
			name, r, corner11, fill, d)
	}
	corner22 := ctrlPixelAt(img, x0+2, y0+2)
	if d := ctrlColorDiff(corner22, fill); d <= 6 {
		t.Errorf("%s at %+v: pixel (2,2)=%v already equals active face=%v (diff=%d); expected concentric 8px segment radius, looks like hardcoded 4px",
			name, r, corner22, fill, d)
	}
}

func TestThemeRadii(t *testing.T) {
	if radiusChip != 8 || radiusControl != 10 || radiusPopover != 12 ||
		radiusCard != 14 || radiusDialog != 18 || radiusSheet != 20 || radiusPill != 999 {
		t.Fatalf("unexpected radius scale: chip=%v control=%v popover=%v card=%v dialog=%v sheet=%v pill=%v",
			radiusChip, radiusControl, radiusPopover, radiusCard, radiusDialog, radiusSheet, radiusPill)
	}
	for _, tc := range []struct {
		name string
		th   *ui.Theme
	}{
		{"light", ui.LightTheme()},
		{"dark", ui.DarkTheme()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			styleTheme(tc.th)
			if tc.th.Radius != radiusControl {
				t.Errorf("Radius = %v, want %v", tc.th.Radius, radiusControl)
			}
			if tc.th.DialogRadius != radiusDialog {
				t.Errorf("DialogRadius = %v, want %v", tc.th.DialogRadius, radiusDialog)
			}
			if tc.th.PopupRadius != radiusPopover {
				t.Errorf("PopupRadius = %v, want %v", tc.th.PopupRadius, radiusPopover)
			}
			if tc.th.ToastRadius != radiusPopover {
				t.Errorf("ToastRadius = %v, want %v", tc.th.ToastRadius, radiusPopover)
			}
			if tc.th.TooltipRadius != radiusChip {
				t.Errorf("TooltipRadius = %v, want %v", tc.th.TooltipRadius, radiusChip)
			}
		})
	}
}

func TestControlWrappersCornerRadius(t *testing.T) {
	th := ui.LightTheme()
	styleTheme(th)

	textSig := ui.NewSignal("")
	areaSig := ui.NewSignal("")
	selSig := ui.NewSignal("One")
	segSig := ui.NewSignal(0)
	segSomeSig := ui.NewSignal(0)
	rawSegSig := ui.NewSignal(0)
	flatSig := ui.NewSignal("")

	tt := ui.NewTester(func() {
		ui.ThemeScope(th, func() {
			ui.Column().Style(s.Padding(20), s.Gap(12), s.Background(s.Palette.Background)).Children(func() {
				uiButton("WrappedBtn").Label("WrappedBtn")
				uiPrimaryButton("WrappedPrimary").Label("WrappedPrimary")
				uiTextInput(textSig).Label("WrappedInput").Style(s.Width(180))
				uiTextArea(areaSig).Label("WrappedArea").Style(s.Width(180), s.Height(60))
				uiSelect(selSig, []string{"One", "Two"}).Label("WrappedSelect").Style(s.Width(140))
				seg := uiSegmented(segSig, "SegAlpha", "SegBeta")
				seg.Label("WrappedSeg").Style(s.AlignSelf(s.Start))
				seg.Choice(0).Label("WrappedSeg0")
				segmentedSome(segSomeSig, []string{"SomeAlpha", "SomeBeta"}, []bool{false, true}, nil).Label("WrappedSegSome")
				uiTextInput(flatSig).Label("FlatInput").Style(s.Width(180), s.Radius(0), s.Background(s.Hex("#336699")))
				// Negative controls: bare ui.Button (6px) and bare ui.Segmented (6px outer / 4px inner).
				ui.Button("RawBtn").Label("RawBtn").Style(s.Background(s.Hex("#336699")))
				rawSeg := ui.Segmented(rawSegSig, "RawSegAlpha", "RawSegBeta")
				rawSeg.Label("RawSeg").Style(s.AlignSelf(s.Start))
				rawSeg.Choice(0).Label("RawSeg0")
			})
		})
	}, 420, 680)
	t.Cleanup(tt.Close)
	tt.Frame()

	img := tt.Image()
	for _, name := range []string{
		"WrappedBtn", "WrappedPrimary", "WrappedInput", "WrappedArea",
		"WrappedSelect", "WrappedSeg", "WrappedSegSome",
	} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("control %q not found", name)
		}
		assertRoundedControl(t, img, name, r)
	}

	// Verify active inner segments use concentric 8px corners on both uiSegmented and segmentedSome.
	for _, segName := range []string{"WrappedSeg0", "SomeAlpha"} {
		r, ok := tt.Find(segName)
		if !ok {
			t.Fatalf("segment %q not found", segName)
		}
		assertRoundedSegment(t, img, segName, r)
	}

	// Verify explicit caller .Style(s.Radius(0)) override still works.
	flatRect, ok := tt.Find("FlatInput")
	if !ok {
		t.Fatal("FlatInput not found")
	}
	fx, fy := int(flatRect.X+0.5), int(flatRect.Y+0.5)
	pageBg := ctrlPixelAt(img, 2, 2)
	if ctrlColorDiff(ctrlPixelAt(img, fx+1, fy+1), pageBg) <= 12 {
		t.Errorf("FlatInput with explicit Radius(0) did not paint corner (1,1): got %v, pageBg %v",
			ctrlPixelAt(img, fx+1, fy+1), pageBg)
	}

	// Negative control: bare ui.Button (6px) paints pixel (2,2).
	rawRect, ok := tt.Find("RawBtn")
	if !ok {
		t.Fatal("RawBtn not found")
	}
	rx, ry := int(rawRect.X+0.5), int(rawRect.Y+0.5)
	if ctrlColorDiff(ctrlPixelAt(img, rx+2, ry+2), pageBg) <= 12 {
		t.Errorf("sanity check failed: RawBtn (6px) should paint (2,2), got %v vs pageBg %v",
			ctrlPixelAt(img, rx+2, ry+2), pageBg)
	}

	// Negative control: bare ui.Segmented inner segment (4px) paints pixel (2,2) with full face.
	rawSeg0, ok := tt.Find("RawSeg0")
	if !ok {
		t.Fatal("RawSeg0 not found")
	}
	sx, sy := int(rawSeg0.X+0.5), int(rawSeg0.Y+0.5)
	rawFill := ctrlPixelAt(img, sx+12, sy+2)
	if d := ctrlColorDiff(ctrlPixelAt(img, sx+2, sy+2), rawFill); d > 6 {
		t.Errorf("sanity check failed: RawSeg0 (4px) should paint (2,2) with face %v, got %v (diff=%d)",
			rawFill, ctrlPixelAt(img, sx+2, sy+2), d)
	}
}

func TestControlRadiiOnAppPages(t *testing.T) {
	a, _, tt := newTestApp(t)
	tt.Resize(1120, 760)
	goPage := func(path string) *image.RGBA {
		t.Helper()
		a.navigate(path)
		a.bump()
		frames(tt)
		return tt.Image()
	}

	// Models page: segmented tabs + primary/secondary buttons.
	img := goPage("/models")
	if r, ok := tt.AccessByRole(ui.RoleRadioGroup, i18n.T("Kind of model")); ok {
		assertRoundedControl(t, img, "/models:Segmented(Kind of model)", r.Bounds)
	} else {
		t.Fatal("/models: Kind of model segmented control not found")
	}
	if r, ok := tt.AccessByRole(ui.RoleRadio, i18n.T("Speech models")); ok {
		assertRoundedSegment(t, img, "/models:Segment(Speech models)", r.Bounds)
	} else {
		t.Fatal("/models: Speech models segment not found")
	}
	if r, ok := tt.AccessByRole(ui.RoleButton, i18n.T("Download")); ok {
		assertRoundedControl(t, img, "/models:Button(Download)", r.Bounds)
	}

	// History page: segmented feature tabs + search input.
	img = goPage("/history")
	if r, ok := tt.AccessByRole(ui.RoleRadioGroup, i18n.T("Feature")); ok {
		assertRoundedControl(t, img, "/history:Segmented(Feature)", r.Bounds)
	} else {
		t.Fatal("/history: Feature segmented control not found")
	}
	if r, ok := tt.AccessByRole(ui.RoleTextField, i18n.T("Search the history")); ok {
		assertRoundedControl(t, img, "/history:Search(Search the history)", r.Bounds)
	} else {
		t.Fatal("/history: Search the history input not found")
	}

	// Settings → Appearance: theme & scale segmented controls.
	img = goPage("/settings/appearance")
	if r, ok := tt.AccessByRole(ui.RoleRadioGroup, i18n.T("Theme")); ok {
		assertRoundedControl(t, img, "/settings/appearance:Segmented(Theme)", r.Bounds)
	} else {
		t.Fatal("/settings/appearance: Theme segmented control not found")
	}

	// Settings → General: App language Select.
	img = goPage("/settings/general")
	if r, ok := tt.AccessByRole(ui.RolePopUpButton, i18n.T("App language")); ok {
		assertRoundedControl(t, img, "/settings/general:Select(App language)", r.Bounds)
	} else {
		t.Fatal("/settings/general: App language select not found")
	}

	// Transcribe page: model Select + prompt TextArea (while editing).
	a.settingsOpen = false
	tt.Resize(1120, 1400) // the text areas are below the switches
	goPage("/transcribe")
	click(t, tt, "Edit")
	img = goPage("/transcribe")
	var checkedSelect, checkedArea bool
	for _, acc := range tt.AccessAll() {
		if acc.Bounds.W < 24 || acc.Bounds.H < 20 || acc.Bounds.Y+acc.Bounds.H > 1380 {
			continue
		}
		if acc.Role == ui.RolePopUpButton && !checkedSelect {
			assertRoundedControl(t, img, "/transcribe:Select("+acc.Name+")", acc.Bounds)
			checkedSelect = true
		}
		if acc.Role == ui.RoleTextField && acc.Multiline && !checkedArea {
			assertRoundedControl(t, img, "/transcribe:TextArea("+acc.Name+")", acc.Bounds)
			checkedArea = true
		}
	}
	if !checkedSelect {
		t.Fatal("/transcribe: no visible Select found")
	}
	if !checkedArea {
		// Prompt may sit below the fold on smaller heights; scroll to it.
		scrollToText(a, tt, i18n.T("Prompt"))
		img = tt.Image()
		if r, ok := tt.AccessByRole(ui.RoleTextField, i18n.T("Prompt for %s", i18n.T("Transcribe"))); ok {
			assertRoundedControl(t, img, "/transcribe:TextArea(Prompt)", r.Bounds)
			checkedArea = true
		}
	}
	if !checkedArea {
		t.Fatal("/transcribe: prompt TextArea not found")
	}

	// Dictionary page: search input + Add term button + sort select.
	img = goPage("/dictionary")
	if r, ok := tt.AccessByRole(ui.RoleTextField, i18n.T("Search the dictionary")); ok {
		assertRoundedControl(t, img, "/dictionary:Search(Search the dictionary)", r.Bounds)
	} else {
		t.Fatal("/dictionary: Search the dictionary input not found")
	}
	if r, ok := tt.AccessByRole(ui.RoleButton, i18n.T("Add term")); ok {
		assertRoundedControl(t, img, "/dictionary:Button(Add term)", r.Bounds)
	} else {
		t.Fatal("/dictionary: Add term button not found")
	}
	if r, ok := tt.AccessByRole(ui.RolePopUpButton, i18n.T("Sort terms")); ok {
		assertRoundedControl(t, img, "/dictionary:Select(Sort terms)", r.Bounds)
	} else {
		t.Fatal("/dictionary: Sort terms select not found")
	}
}

func TestNoBareMyGoControlsInApp(t *testing.T) {
	forbidden := map[string]bool{
		"Button":        true,
		"PrimaryButton": true,
		"TextInput":     true,
		"TextArea":      true,
		"Select":        true,
		"Segmented":     true,
		"Tabs":          true,
		"Combobox":      true,
		"Autocomplete":  true,
		"MenuButton":    true,
		"Toggle":        true,
		"SearchField":   true,
		"Collapsible":   true,
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read app dir: %v", err)
	}
	fset := token.NewFileSet()
	var violations []string
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "ui_controls.go" {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || id.Name != "ui" {
				return true
			}
			if forbidden[sel.Sel.Name] {
				pos := fset.Position(call.Pos())
				violations = append(violations, filepath.Base(pos.Filename)+":"+strings.TrimPrefix(pos.String(), pos.Filename+":")+" calls ui."+sel.Sel.Name)
			}
			return true
		})
	}
	if len(violations) > 0 {
		t.Fatalf("bare MyGo control calls found (use ui_controls.go wrappers or collapsible instead):\n%s", strings.Join(violations, "\n"))
	}
}
