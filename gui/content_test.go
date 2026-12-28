package main

import (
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
