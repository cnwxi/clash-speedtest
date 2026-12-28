package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func newTestModel(t *testing.T) (*guiModel, fyne.Window) {
	t.Helper()
	application := test.NewApp()
	application.Settings().SetTheme(&desktopTheme{})
	t.Cleanup(application.Quit)
	if err := lang.AddTranslationsForLocale([]byte(`{"(Select one)":"请选择"}`), fyne.Locale("zh-Hans")); err != nil {
		t.Fatal(err)
	}
	window := application.NewWindow("GUI layout test")
	t.Cleanup(window.Close)
	model := newGUIModel(window)
	window.SetContent(model.content())
	window.Show()
	return model, window
}

func TestSettingsPrimaryParametersUseOneColumn(t *testing.T) {
	model, window := newTestModel(t)
	window.Resize(fyne.NewSize(1360, 860))
	driver := fyne.CurrentApp().Driver()
	controls := []fyne.CanvasObject{
		model.mode, model.timeout, model.parallel, model.concurrent, model.download, model.upload,
	}
	first := driver.AbsolutePositionForObject(controls[0])
	previous := first
	for index, control := range controls {
		position := driver.AbsolutePositionForObject(control)
		if position.X < 0 || position.Y < 0 || control.Size().Width <= 0 || control.Size().Height <= 0 {
			t.Fatalf("control %d was not laid out: position=%v size=%v", index, position, control.Size())
		}
		if difference := position.X - first.X; difference > 0.5 || difference < -0.5 {
			t.Fatalf("control %d starts at x=%.1f, want the same column as x=%.1f", index, position.X, first.X)
		}
		if index > 0 {
			previousBottom := previous.Y + controls[index-1].Size().Height
			if position.Y < previousBottom {
				t.Fatalf("control %d at y=%.1f overlaps the previous row ending at y=%.1f", index, position.Y, previousBottom)
			}
		}
		previous = position
	}
}

func TestLongSettingsValuesTruncateWithoutGrowingThePane(t *testing.T) {
	model, window := newTestModel(t)
	window.Resize(fyne.NewSize(1360, 860))
	root := window.Content().(*container.Split)
	beforePane := root.Leading.Size()
	beforeContent := model.leftScroll.Content.MinSize()
	beforeCLI := model.cliPath.Size()
	beforeConfig := model.config.Size()

	longPath := "/Users/xavier/" + strings.Repeat("very-long-directory-name/", 12) + "clash-speedtest"
	longURL := "https://example.com/subscribe?token=" + strings.Repeat("abcdefghijklmnopqrstuvwxyz", 8)
	model.cliPath.SetText(longPath)
	model.config.SetText(longURL)

	if root.Leading.Size() != beforePane {
		t.Fatalf("settings pane width changed from %v to %v after entering long values", beforePane, root.Leading.Size())
	}
	if after := model.leftScroll.Content.MinSize(); after.Width != beforeContent.Width {
		t.Fatalf("settings minimum width changed from %.1f to %.1f after entering long values", beforeContent.Width, after.Width)
	}
	if model.cliPath.Size() != beforeCLI || model.config.Size() != beforeConfig {
		t.Fatalf("input widths changed: cli %v -> %v, config %v -> %v", beforeCLI, model.cliPath.Size(), beforeConfig, model.config.Size())
	}
	if model.cliPath.Text != longPath || model.config.Text != longURL {
		t.Fatal("long input values were changed instead of only being truncated visually")
	}

	for _, entry := range []*widget.Entry{model.cliPath, model.config} {
		var renderer *clippedInputRenderer
		for _, input := range model.inputs {
			if input.entry == entry {
				renderer, _ = test.WidgetRenderer(input).(*clippedInputRenderer)
				break
			}
		}
		if renderer == nil || !renderer.ellipsis.Visible() || !renderer.mask.Visible() {
			t.Fatalf("entry %q has no visible overflow ellipsis", entry.Text[:24])
		}
	}

	model.config.SetText("short.yaml")
	for _, input := range model.inputs {
		if input.entry == model.config {
			renderer := test.WidgetRenderer(input).(*clippedInputRenderer)
			if renderer.ellipsis.Visible() {
				t.Fatal("short input still shows an overflow ellipsis")
			}
		}
	}
}

func TestBottomLogBarExpandsAndCollapsesDetails(t *testing.T) {
	model, window := newTestModel(t)
	window.Resize(fyne.NewSize(1000, 650))
	driver := fyne.CurrentApp().Driver()
	workspacePosition := driver.AbsolutePositionForObject(model.workspace)
	togglePosition := driver.AbsolutePositionForObject(model.logToggle)
	collapsedTogglePosition := togglePosition
	collapsedToggleSize := model.logToggle.Size()

	// The collapsed dock is a full-width bottom bar, not a button in the
	// top-right status area. Only the bar is visible until it is clicked.
	if model.logPanel.Visible() || !model.logToggle.Visible() {
		t.Fatal("collapsed dock should show its bar and hide detailed logs")
	}
	if model.logToggle.Text != logBarTitle || strings.Contains(model.logToggle.Text, "展开") || strings.Contains(model.logToggle.Text, "收起") {
		t.Fatalf("collapsed bar label = %q, want %q without action text", model.logToggle.Text, logBarTitle)
	}
	if model.logToggle.Icon != triangleRightIcon || model.logToggle.IconPlacement != widget.ButtonIconLeadingText || model.logToggle.Alignment != widget.ButtonAlignLeading {
		t.Fatal("collapsed bar does not show a left-aligned right-pointing triangle before its title")
	}
	toggleObjects := test.WidgetRenderer(model.logToggle).Objects()
	if len(toggleObjects) < 4 {
		t.Fatalf("log bar renderer has %d objects, want background, tap layer, label and icon", len(toggleObjects))
	}
	for _, object := range toggleObjects[2:] {
		if difference := object.Position().Y + object.Size().Height/2 - model.logToggle.Size().Height/2; difference > 0.5 || difference < -0.5 {
			t.Fatalf("log bar text or icon centre is off vertically by %.2f px", difference)
		}
	}
	if model.logToggle.Size().Width < model.workspace.Size().Width*0.8 {
		t.Fatalf("log bar width = %.1f, want a full-width dock inside %.1f workspace", model.logToggle.Size().Width, model.workspace.Size().Width)
	}
	toggleBottom := togglePosition.Y + model.logToggle.Size().Height
	workspaceBottom := workspacePosition.Y + model.workspace.Size().Height
	if toggleBottom < workspaceBottom-8 || toggleBottom > workspaceBottom+0.5 {
		t.Fatalf("log bar bottom = %.1f, want it docked at workspace bottom %.1f", toggleBottom, workspaceBottom)
	}

	model.logToggle.OnTapped()
	togglePosition = driver.AbsolutePositionForObject(model.logToggle)
	logPosition := driver.AbsolutePositionForObject(model.logPanel)
	if !model.logPanel.Visible() || !model.logToggle.Visible() || model.logToggle.Text != logBarTitle || model.logToggle.Icon != triangleUpIcon {
		t.Fatalf("expanded state invalid: details=%v bar=%v label=%q", model.logPanel.Visible(), model.logToggle.Visible(), model.logToggle.Text)
	}
	if logPosition.Y+model.logPanel.Size().Height > togglePosition.Y+0.5 {
		t.Fatalf("log details end at %.1f, want them above the bar starting at %.1f", logPosition.Y+model.logPanel.Size().Height, togglePosition.Y)
	}
	if difference := togglePosition.Y - collapsedTogglePosition.Y; difference > 0.5 || difference < -0.5 {
		t.Fatalf("bottom bar moved by %.1f px when details expanded", difference)
	}

	model.logToggle.OnTapped()
	togglePosition = driver.AbsolutePositionForObject(model.logToggle)
	if model.logPanel.Visible() || !model.logToggle.Visible() || model.logToggle.Text != logBarTitle || model.logToggle.Icon != triangleRightIcon {
		t.Fatalf("collapsed state invalid: details=%v bar=%v label=%q", model.logPanel.Visible(), model.logToggle.Visible(), model.logToggle.Text)
	}
	if difference := togglePosition.Y - collapsedTogglePosition.Y; difference > 0.5 || difference < -0.5 {
		t.Fatalf("collapsed bar returned to y=%.1f instead of %.1f", togglePosition.Y, collapsedTogglePosition.Y)
	}
	if difference := model.logToggle.Size().Width - collapsedToggleSize.Width; difference > 0.5 || difference < -0.5 {
		t.Fatalf("collapsed bar width = %.1f, want %.1f", model.logToggle.Size().Width, collapsedToggleSize.Width)
	}
}

func TestTableColumnNeedsFollowTheWidestCell(t *testing.T) {
	model, _ := newTestModel(t)
	model.headers = []string{"序号", "节点名称", "类型", "延迟", "抖动", "丢包率", "下载速度"}
	model.resetColumnNeeds(model.headers)
	if !model.updateColumnNeeds([]string{"1.", "东京", "Vless", "42ms", "8ms", "0.0%", "4.51MB/s"}) {
		t.Fatal("first measured result did not update any column")
	}
	normalSpeedWidth := model.columnNeeds[6]
	if !model.updateColumnNeeds([]string{"14.", "洛杉矶", "Vless", "179ms", "78ms", "16.7%", "download request to https://example.com failed: context deadline exceeded"}) {
		t.Fatal("long speed error did not update its column")
	}
	if model.columnNeeds[6] <= normalSpeedWidth*2 {
		t.Fatalf("speed column need = %.1f after long error, normal value measured %.1f", model.columnNeeds[6], normalSpeedWidth)
	}
	if model.updateColumnNeeds([]string{"2.", "新加坡", "SS", "31ms", "5ms", "0.0%", "N/A"}) {
		t.Fatal("shorter values unexpectedly enlarged a column")
	}
}

func TestSettingsAccordionUsesRightAndDownTriangles(t *testing.T) {
	model, _ := newTestModel(t)
	items := model.sections.Items
	if len(items) == 0 {
		t.Fatal("settings accordion has no sections")
	}
	headers := func() []*widget.Button {
		objects := test.WidgetRenderer(model.sections).Objects()
		result := make([]*widget.Button, len(items))
		for index := range items {
			result[index] = objects[index].(*widget.Button)
		}
		return result
	}
	for index, header := range headers() {
		if items[index].Open || header.Icon != triangleRightIcon {
			t.Fatalf("section %d starts open=%v icon=%v, want closed with right-pointing triangle", index, items[index].Open, header.Icon)
		}
	}

	model.sections.Open(0)
	buttons := headers()
	if !items[0].Open || !items[0].Detail.Visible() || buttons[0].Icon != triangleDownIcon {
		t.Fatalf("opened section state invalid: open=%v detail=%v icon=%v", items[0].Open, items[0].Detail.Visible(), buttons[0].Icon)
	}
	for index := 1; index < len(buttons); index++ {
		if buttons[index].Icon != triangleRightIcon {
			t.Fatalf("closed section %d icon=%v, want right-pointing triangle", index, buttons[index].Icon)
		}
	}

	model.sections.Close(0)
	if buttons := headers(); items[0].Open || buttons[0].Icon != triangleRightIcon {
		t.Fatalf("collapsed section icon=%v open=%v, want right-pointing triangle", buttons[0].Icon, items[0].Open)
	}
}

func TestSettingsEntriesAcceptInputAndForwardWheelEvents(t *testing.T) {
	model, window := newTestModel(t)
	window.Resize(fyne.NewSize(1000, 650))
	canvas := window.Canvas()

	for _, entry := range []*widget.Entry{
		model.cliPath, model.config, model.output, model.filter, model.block,
		model.timeout, model.parallel, model.concurrent, model.download, model.upload,
		model.serverURL, model.userAgent, model.maxLatency, model.maxLoss, model.minDown,
		model.minUp, model.earlyStop, model.unlock, model.unlockReq, model.unlockTime,
		model.nameFormat, model.gistToken, model.gistAddr, model.repoToken, model.repoAddr,
		model.repoFile, model.repoBranch,
	} {
		if entry.Wrapping != fyne.TextWrapOff || entry.Scroll != container.ScrollNone {
			t.Fatalf("entry %q can still capture wheel events: wrapping=%v scroll=%v", entry.Text, entry.Wrapping, entry.Scroll)
		}
	}

	// Click the field the way the desktop driver does. It must take keyboard
	// focus and accept text after the pane's scroll handling is configured.
	model.config.MouseDown(&desktop.MouseEvent{Button: desktop.MouseButtonPrimary})
	if focused := canvas.Focused(); focused != model.config {
		t.Fatalf("focused object = %T %p, want config entry %p", focused, focused, model.config)
	}
	test.Type(canvas.Focused(), "https://example.com/subscription.yaml")
	if model.config.Text != "https://example.com/subscription.yaml" {
		t.Fatalf("typed config = %q", model.config.Text)
	}

	// A wheel event over an input belongs to the settings pane. Before the
	// entry's private scroller was disabled, that scroller consumed the event
	// and the pane stayed still.
	model.leftScroll.ScrollToOffset(fyne.NewPos(0, 0))
	entryPosition := fyne.CurrentApp().Driver().AbsolutePositionForObject(model.config)
	pointer := entryPosition.Add(fyne.NewPos(model.config.Size().Width/2, model.config.Size().Height/2))
	test.Scroll(canvas, pointer, 0, -120)
	if offset := model.leftScroll.Offset.Y; offset == 0 {
		t.Fatalf("wheel over config entry did not scroll settings pane; pointer=%v", pointer)
	}

	// The password constructor uses the same configuration.
	if model.gistToken.Password != true || model.gistToken.Wrapping != fyne.TextWrapOff || model.gistToken.Scroll != container.ScrollNone {
		t.Fatalf("password entry lost its masking or wheel pass-through: %#v", model.gistToken)
	}
}

func TestSettingsAndWorkspaceDoNotOverlapAtMinimumWidth(t *testing.T) {
	model, window := newTestModel(t)
	canvas := window.Canvas()
	root, ok := window.Content().(*container.Split)
	if !ok {
		t.Fatal("content root is not a horizontal split")
	}

	// The desktop driver uses the content minimum as the native window's
	// minimum size. Resizing to exactly that size exercises the tightest layout
	// the user can reach by dragging the window edge.
	minimum := root.MinSize()
	// A padded desktop canvas surrounds the content with theme.Padding on both
	// sides; the native window minimum is therefore the padded canvas size.
	window.Resize(fyne.NewSize(minimum.Width+theme.Padding()*2, 620))

	if got := root.Leading.Size().Width; got < settingsPaneMinWidth {
		t.Fatalf("settings viewport width = %.1f at minimum window width, want at least %d", got, settingsPaneMinWidth)
	}
	if got := root.Trailing.Size().Width; got < workspacePaneMinWidth {
		t.Fatalf("workspace width = %.1f at minimum window width, want at least %d", got, workspacePaneMinWidth)
	}
	if contentWidth := model.leftScroll.Content.MinSize().Width; contentWidth > model.leftScroll.Size().Width-12 {
		t.Fatalf("settings content width %.1f does not leave room for the scroll bar in %.1f px viewport", contentWidth, model.leftScroll.Size().Width)
	}
	if gap := root.Trailing.Position().X - (root.Leading.Position().X + root.Leading.Size().Width); gap < 0 {
		t.Fatalf("settings and workspace overlap by %.1f px at minimum width", -gap)
	}
	if right := root.Trailing.Position().X + root.Trailing.Size().Width; right > canvas.Size().Width+0.5 {
		t.Fatalf("workspace extends %.1f px past the minimum window width", right-canvas.Size().Width)
	}

	// Wider windows still allocate extra space to the settings pane instead of
	// freezing it at its minimum width.
	window.Resize(fyne.NewSize(1360, 860))
	if got := model.leftScroll.Size().Width; got <= settingsPaneMinWidth {
		t.Fatalf("settings width = %.1f at 1360 px, want responsive growth above %d", got, settingsPaneMinWidth)
	}
}
